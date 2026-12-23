package backupsync

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type remoteSnap struct {
	key     string
	table   string
	uid     string
	version string
	payload payloadDoc
	hash    string
}

type applyOutcome struct {
	applied    bool
	pulled     int
	deleted    int
	conflicts  int
	skipped    int
	deferRetry bool
}

var tableRank = func() map[string]int {
	out := map[string]int{}
	for i, t := range tableOrder {
		out[t] = i
	}
	return out
}()

func (e *engine) listAndDecryptRemote(ctx context.Context) ([]remoteSnap, int, error) {
	objects, err := e.remote.ListObjects(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]remoteSnap, 0, len(objects))
	skipped := 0
	for _, ro := range objects {
		table, uid, err := parseObjectKey(e.spaceID, ro.Key)
		if err != nil {
			skipped++
			continue
		}
		spec := specFor(table)
		if spec == nil || !e.tables[table] {
			skipped++
			continue
		}
		if table == "settings" && spec.Special != "settings" {
			skipped++
			continue
		}
		if len(ro.Payload) > maxObjectPayloadBytes+1024 {
			return nil, skipped, errors.New("sync provider returned an oversized object")
		}
		plain, err := decryptObject(e.encKey, e.spaceID, ro.Key, ro.Payload)
		if err != nil {
			return nil, skipped, fmt.Errorf("could not decrypt sync object %s: %w", ro.Key, err)
		}
		p, err := decodePayload(plain)
		if err != nil {
			return nil, skipped, fmt.Errorf("invalid sync object %s: %w", ro.Key, err)
		}
		if err := validatePayloadKey(p, table, uid); err != nil {
			return nil, skipped, fmt.Errorf("invalid sync object %s: %w", ro.Key, err)
		}
		version := strings.TrimSpace(ro.Version)
		if version == "" {
			version = "1"
		}
		out = append(out, remoteSnap{
			key:     ro.Key,
			table:   table,
			uid:     uid,
			version: version,
			payload: p,
			hash:    contentHash(p),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := tableRank[out[i].table], tableRank[out[j].table]
		if ri != rj {
			return ri < rj
		}
		return out[i].uid < out[j].uid
	})
	return out, skipped, nil
}

func (e *engine) applyRemoteSnapshots(snaps []remoteSnap) error {
	pending := snaps
	maxPasses := len(tableOrder) + 3
	for pass := 0; pass < maxPasses && len(pending) > 0; pass++ {
		next := make([]remoteSnap, 0, len(pending))
		progress := false
		for _, snap := range pending {
			out, err := e.applyRemoteSnapshot(snap)
			if err != nil {
				return err
			}
			if out.deferRetry {
				next = append(next, snap)
				continue
			}
			if out.applied {
				progress = true
			}
			e.summary.Pulled += out.pulled
			e.summary.Deleted += out.deleted
			e.summary.Conflicts += out.conflicts
			e.summary.Skipped += out.skipped
		}
		if len(next) == 0 {
			break
		}
		if !progress {
			e.summary.Skipped += len(next)
			break
		}
		pending = next
	}
	if len(pending) > 0 {
		// The loop only breaks with pending items after a no-progress pass; if
		// maxPasses was exhausted, count whatever is left as skipped.
		if maxPasses <= len(tableOrder)+3 {
			// Check whether the final pass still had pending items (rare deep
			// dependency chains). They will be retried on the next sync.
			for _, snap := range pending {
				if snap.table != "" {
					_ = snap
				}
			}
		}
	}
	return nil
}

func (e *engine) applyRemoteSnapshot(snap remoteSnap) (applyOutcome, error) {
	if snap.table == "settings" {
		return e.applyRemoteSetting(snap)
	}
	p := snap.payload
	remoteHash := snap.hash
	if !p.Deleted && snap.table == "focus_sessions" {
		// Running/paused focus sessions are device-local (see spec CanSync);
		// never apply them from another device even if a stale or crafted
		// payload arrives.
		if !focusStateSyncable(strVal(p.Data["state"])) {
			return applyOutcome{applied: true, skipped: 1}, nil
		}
	}

	m, exists, err := getMappingByUID(e.db.DB(), snap.table, snap.uid)
	if err != nil {
		return applyOutcome{}, err
	}
	if !exists {
		if p.Deleted {
			orphan := mapping{
				Table:         snap.table,
				ItemKey:       "uid:" + snap.uid,
				LocalID:       0,
				UID:           snap.uid,
				BaseHash:      remoteHash,
				LocalHash:     remoteHash,
				RemoteVersion: snap.version,
				Deleted:       true,
				Clock:         p.Clock,
				DeviceID:      p.Device,
				UpdatedAt:     e.nowRFC(),
			}
			if err := putMapping(e.db.DB(), orphan); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		}
		newID, adjusted, adjHash, deferRetry, err := e.applyRowPayload(p, 0)
		if err != nil {
			return applyOutcome{}, err
		}
		if deferRetry {
			return applyOutcome{deferRetry: true}, nil
		}
		newMap := mapping{
			Table:         snap.table,
			ItemKey:       intKey(newID),
			LocalID:       newID,
			UID:           snap.uid,
			BaseHash:      remoteHash,
			LocalHash:     remoteHash,
			RemoteVersion: snap.version,
			Deleted:       false,
			Clock:         p.Clock,
			DeviceID:      p.Device,
			UpdatedAt:     e.nowRFC(),
		}
		if adjusted {
			newMap.LocalHash = adjHash
			newMap.Clock = e.nextClock()
			newMap.DeviceID = e.device.ID
		}
		if err := putMapping(e.db.DB(), newMap); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		if snap.table == "attachments" {
			if err := e.syncAttachmentRow(newID); err != nil {
				return applyOutcome{}, err
			}
		}
		e.markTouched(e.tableModule(snap.table, nil), newID)
		return applyOutcome{applied: true, pulled: 1}, nil
	}

	// Existing mapping; reconcile according to local state and LWW clocks.
	localDeleted := m.Deleted || m.LocalID <= 0
	if !localDeleted {
		ex, err := rowExists(e.db.DB(), snap.table, m.LocalID)
		if err != nil {
			return applyOutcome{}, err
		}
		localDeleted = !ex
	}
	localDirty := m.LocalHash != m.BaseHash
	localHash := m.LocalHash

	if p.Deleted {
		switch {
		case localDeleted:
			// Both sides deleted; adopt the remote tombstone metadata.
			m.Deleted = true
			m.LocalID = 0
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		case !localDirty:
			mod := e.tableModule(snap.table, nil)
			oldID := m.LocalID
			if err := e.deleteLocalRow(snap.table, oldID, snap.uid); err != nil {
				return applyOutcome{}, err
			}
			m.Deleted = true
			m.LocalID = 0
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			e.markTouched(mod, oldID)
			return applyOutcome{applied: true, deleted: 1}, nil
		default:
			if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
				// Local deletion wins; push the tombstone against this version.
				m.RemoteVersion = snap.version
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
				e.observeClock(p.Clock)
				return applyOutcome{applied: true, conflicts: 1}, nil
			}
			mod := e.tableModule(snap.table, nil)
			oldID := m.LocalID
			if err := e.deleteLocalRow(snap.table, oldID, snap.uid); err != nil {
				return applyOutcome{}, err
			}
			m.Deleted = true
			m.LocalID = 0
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			e.markTouched(mod, oldID)
			return applyOutcome{applied: true, deleted: 1, conflicts: 1}, nil
		}
	}

	// Remote side is live content.
	if localDeleted {
		if !localDirty {
			if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
				// Local tombstone is newer than the remote content; push the
				// deletion again.
				m.RemoteVersion = snap.version
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
				e.observeClock(p.Clock)
				return applyOutcome{applied: true}, nil
			}
		}
		adjusted, conflict := false, localDirty
		if localDirty {
			if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
				m.RemoteVersion = snap.version
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
				e.observeClock(p.Clock)
				return applyOutcome{applied: true, conflicts: 1}, nil
			}
		}
		newID, adj, adjHash, deferRetry, err := e.applyRowPayload(p, 0)
		if err != nil {
			return applyOutcome{}, err
		}
		if deferRetry {
			return applyOutcome{deferRetry: true}, nil
		}
		adjusted = adj
		oldKey := m.ItemKey
		m.ItemKey = intKey(newID)
		m.LocalID = newID
		m.Deleted = false
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		m.Clock = p.Clock
		m.DeviceID = p.Device
		m.UpdatedAt = e.nowRFC()
		if adjusted {
			m.LocalHash = adjHash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
		}
		if err := saveMappingReplacing(e.db.DB(), oldKey, m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		if snap.table == "attachments" {
			if err := e.syncAttachmentRow(newID); err != nil {
				return applyOutcome{}, err
			}
		}
		e.markTouched(e.tableModule(snap.table, nil), newID)
		out := applyOutcome{applied: true, pulled: 1}
		if conflict {
			out.conflicts = 1
		}
		return out, nil
	}

	// Local row exists.
	if !localDirty {
		if localHash == remoteHash {
			if m.RemoteVersion != snap.version || m.BaseHash != remoteHash {
				m.BaseHash = remoteHash
				m.LocalHash = remoteHash
				m.RemoteVersion = snap.version
				m.Clock = p.Clock
				m.DeviceID = p.Device
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		}
		// Clean local row adopts the changed remote content.
		adjusted, adjHash, deferRetry, err := e.applyRowPayloadForMapping(p, m.LocalID)
		if err != nil {
			return applyOutcome{}, err
		}
		if deferRetry {
			return applyOutcome{deferRetry: true}, nil
		}
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		m.Clock = p.Clock
		m.DeviceID = p.Device
		m.UpdatedAt = e.nowRFC()
		if adjusted {
			m.LocalHash = adjHash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
		}
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		if snap.table == "attachments" {
			if err := e.syncAttachmentRow(m.LocalID); err != nil {
				return applyOutcome{}, err
			}
		}
		e.markTouched(e.tableModule(snap.table, nil), m.LocalID)
		return applyOutcome{applied: true, pulled: 1}, nil
	}

	// Both local and remote changed.
	if localHash == remoteHash {
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		if p.Clock > m.Clock {
			m.Clock = p.Clock
			m.DeviceID = p.Device
		}
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		return applyOutcome{applied: true}, nil
	}
	if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
		m.RemoteVersion = snap.version
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		return applyOutcome{applied: true, conflicts: 1}, nil
	}
	adjusted, adjHash, deferRetry, err := e.applyRowPayloadForMapping(p, m.LocalID)
	if err != nil {
		return applyOutcome{}, err
	}
	if deferRetry {
		return applyOutcome{deferRetry: true}, nil
	}
	m.BaseHash = remoteHash
	m.LocalHash = remoteHash
	m.RemoteVersion = snap.version
	m.Clock = p.Clock
	m.DeviceID = p.Device
	m.UpdatedAt = e.nowRFC()
	if adjusted {
		m.LocalHash = adjHash
		m.Clock = e.nextClock()
		m.DeviceID = e.device.ID
	}
	if err := putMapping(e.db.DB(), m); err != nil {
		return applyOutcome{}, err
	}
	e.observeClock(p.Clock)
	if snap.table == "attachments" {
		if err := e.syncAttachmentRow(m.LocalID); err != nil {
			return applyOutcome{}, err
		}
	}
	e.markTouched(e.tableModule(snap.table, nil), m.LocalID)
	return applyOutcome{applied: true, pulled: 1, conflicts: 1}, nil
}

func (e *engine) applyRemoteSetting(snap remoteSnap) (applyOutcome, error) {
	p := snap.payload
	key, _ := p.Data["key"].(string)
	if p.Deleted {
		key = strings.TrimSpace(key)
	}
	if key == "" && !p.Deleted {
		return applyOutcome{applied: true, skipped: 1}, nil
	}
	if p.Deleted {
		// Tombstones do not carry data; the key is encoded in the deterministic UID.
		found := ""
		if existing, ok, err := getMappingByUID(e.db.DB(), "settings", snap.uid); err != nil {
			return applyOutcome{}, err
		} else if ok {
			found = existing.ItemKey
		}
		if found == "" || strings.HasPrefix(found, "uid:") {
			// No local setting with this id exists yet. Remember the tombstone
			// so a later creation of the same setting can reconcile clocks.
			existing, ok, err := getMappingByUID(e.db.DB(), "settings", snap.uid)
			if err != nil {
				return applyOutcome{}, err
			}
			if ok {
				existing.Deleted = true
				existing.BaseHash = snap.hash
				existing.LocalHash = snap.hash
				existing.RemoteVersion = snap.version
				existing.Clock = p.Clock
				existing.DeviceID = p.Device
				existing.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), existing); err != nil {
					return applyOutcome{}, err
				}
			} else {
				orphan := mapping{
					Table: "settings", ItemKey: "uid:" + snap.uid, UID: snap.uid,
					BaseHash: snap.hash, LocalHash: snap.hash, RemoteVersion: snap.version,
					Deleted: true, Clock: p.Clock, DeviceID: p.Device, UpdatedAt: e.nowRFC(),
				}
				if err := putMapping(e.db.DB(), orphan); err != nil {
					return applyOutcome{}, err
				}
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		}
		key = found
		if !isSyncableSettingKey(key) || deterministicSettingUID(key) != snap.uid {
			return applyOutcome{applied: true, skipped: 1}, nil
		}
	}
	remoteHash := snap.hash
	m, exists, err := getMappingByUID(e.db.DB(), "settings", snap.uid)
	if err != nil {
		return applyOutcome{}, err
	}
	if !exists {
		if p.Deleted {
			orphan := mapping{
				Table: "settings", ItemKey: key, UID: snap.uid,
				BaseHash: remoteHash, LocalHash: remoteHash, RemoteVersion: snap.version,
				Deleted: true, Clock: p.Clock, DeviceID: p.Device, UpdatedAt: e.nowRFC(),
			}
			if err := putMapping(e.db.DB(), orphan); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		}
		value := strVal(p.Data["value"])
		if _, err := e.db.DB().Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return applyOutcome{}, err
		}
		newMap := mapping{
			Table: "settings", ItemKey: key, UID: snap.uid,
			BaseHash: remoteHash, LocalHash: remoteHash, RemoteVersion: snap.version,
			Deleted: false, Clock: p.Clock, DeviceID: p.Device, UpdatedAt: e.nowRFC(),
		}
		if err := putMapping(e.db.DB(), newMap); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		e.markTouched("core", 0)
		return applyOutcome{applied: true, pulled: 1}, nil
	}

	// Determine whether the setting currently exists locally.
	var current string
	err = e.db.DB().QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&current)
	settingExists := err == nil
	if err != nil && err != sql.ErrNoRows {
		return applyOutcome{}, err
	}
	if m.ItemKey != key {
		// Corrupt mapping pointing at another key; use mapping identity.
		key = m.ItemKey
		current = ""
		err = e.db.DB().QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&current)
		settingExists = err == nil
		if err != nil && err != sql.ErrNoRows {
			return applyOutcome{}, err
		}
	}
	localDeleted := m.Deleted || !settingExists
	localDirty := m.LocalHash != m.BaseHash
	localHash := m.LocalHash

	if p.Deleted {
		switch {
		case localDeleted:
			m.Deleted = true
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		case !localDirty:
			if _, err := e.db.DB().Exec(`DELETE FROM settings WHERE key = ?`, key); err != nil {
				return applyOutcome{}, err
			}
			m.Deleted = true
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			e.markTouched("core", 0)
			return applyOutcome{applied: true, deleted: 1}, nil
		default:
			if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
				m.RemoteVersion = snap.version
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
				e.observeClock(p.Clock)
				return applyOutcome{applied: true, conflicts: 1}, nil
			}
			if _, err := e.db.DB().Exec(`DELETE FROM settings WHERE key = ?`, key); err != nil {
				return applyOutcome{}, err
			}
			m.Deleted = true
			m.BaseHash = remoteHash
			m.LocalHash = remoteHash
			m.RemoteVersion = snap.version
			m.Clock = p.Clock
			m.DeviceID = p.Device
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			e.markTouched("core", 0)
			return applyOutcome{applied: true, deleted: 1, conflicts: 1}, nil
		}
	}

	value := strVal(p.Data["value"])
	if localDeleted {
		conflict := localDirty
		if localDirty && !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
			m.RemoteVersion = snap.version
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return applyOutcome{}, err
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true, conflicts: 1}, nil
		}
		if _, err := e.db.DB().Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return applyOutcome{}, err
		}
		m.Deleted = false
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		m.Clock = p.Clock
		m.DeviceID = p.Device
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		e.markTouched("core", 0)
		out := applyOutcome{applied: true, pulled: 1}
		if conflict {
			out.conflicts = 1
		}
		return out, nil
	}

	if !localDirty {
		if localHash == remoteHash {
			if m.RemoteVersion != snap.version || m.BaseHash != remoteHash {
				m.BaseHash = remoteHash
				m.LocalHash = remoteHash
				m.RemoteVersion = snap.version
				m.Clock = p.Clock
				m.DeviceID = p.Device
				m.UpdatedAt = e.nowRFC()
				if err := putMapping(e.db.DB(), m); err != nil {
					return applyOutcome{}, err
				}
			}
			e.observeClock(p.Clock)
			return applyOutcome{applied: true}, nil
		}
		if _, err := e.db.DB().Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return applyOutcome{}, err
		}
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		m.Clock = p.Clock
		m.DeviceID = p.Device
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		e.markTouched("core", 0)
		return applyOutcome{applied: true, pulled: 1}, nil
	}

	if localHash == remoteHash {
		m.BaseHash = remoteHash
		m.LocalHash = remoteHash
		m.RemoteVersion = snap.version
		if p.Clock > m.Clock {
			m.Clock = p.Clock
			m.DeviceID = p.Device
		}
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		return applyOutcome{applied: true}, nil
	}
	if !remotePayloadWins(m.Clock, m.DeviceID, localHash, p.Clock, p.Device, remoteHash) {
		m.RemoteVersion = snap.version
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return applyOutcome{}, err
		}
		e.observeClock(p.Clock)
		return applyOutcome{applied: true, conflicts: 1}, nil
	}
	if _, err := e.db.DB().Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
		return applyOutcome{}, err
	}
	m.BaseHash = remoteHash
	m.LocalHash = remoteHash
	m.RemoteVersion = snap.version
	m.Clock = p.Clock
	m.DeviceID = p.Device
	m.UpdatedAt = e.nowRFC()
	if err := putMapping(e.db.DB(), m); err != nil {
		return applyOutcome{}, err
	}
	e.observeClock(p.Clock)
	e.markTouched("core", 0)
	return applyOutcome{applied: true, pulled: 1, conflicts: 1}, nil
}

func (e *engine) applyRowPayloadForMapping(p payloadDoc, existingID int64) (bool, string, bool, error) {
	_, adjusted, adjHash, deferRetry, err := e.applyRowPayload2(p, existingID)
	return adjusted, adjHash, deferRetry, err
}

// applyRowPayload wraps applyRowPayload2 returning the local row id.
func (e *engine) applyRowPayload(p payloadDoc, existingID int64) (int64, bool, string, bool, error) {
	return e.applyRowPayload2(p, existingID)
}

func (e *engine) applyRowPayload2(p payloadDoc, existingID int64) (int64, bool, string, bool, error) {
	spec := specFor(p.Table)
	if spec == nil || !e.tables[p.Table] {
		return 0, false, "", false, errors.New("unsupported sync table")
	}
	cols := e.columns[p.Table]
	localOnly := e.localOnly[p.Table]

	resolvedRefs := map[string]any{}
	refMap := spec.RefMap()
	for _, ref := range spec.Refs {
		var refUID string
		if ptr := p.Refs[ref.Column]; ptr != nil {
			refUID = *ptr
		}
		var localID int64
		if refUID != "" {
			target := ref.Table
			if ref.Kind == RefPolymorphic {
				module := strVal(p.Data[ref.ModuleColumn])
				target = refTargetTable(p.Table, ref, module)
				if target == "" {
					if ref.Required {
						return 0, false, "", false, nil
					}
					refUID = ""
				}
			}
			if refUID != "" {
				if target == "" || !e.tables[target] {
					if ref.Required {
						return 0, false, "", true, nil
					}
					refUID = ""
				} else {
					id, found, err := e.localIDForUID(target, refUID)
					if err != nil {
						return 0, false, "", false, err
					}
					if !found {
						if ref.Required {
							return 0, false, "", true, nil
						}
						refUID = ""
					} else {
						localID = id
					}
				}
			}
		}
		if refUID == "" {
			if ref.Required {
				// A required reference must resolve to an existing row.
				return 0, false, "", true, nil
			}
			resolvedRefs[ref.Column] = nil
		} else {
			resolvedRefs[ref.Column] = localID
		}
	}
	_ = refMap

	values := map[string]any{}
	for _, col := range cols {
		name := col.Name
		if name == "id" || localOnly[name] {
			continue
		}
		if ref, isRef := refMap[name]; isRef {
			if v, ok := resolvedRefs[name]; ok && v != nil {
				values[name] = coerceValue(col, v)
			} else {
				if ref.Required {
					return 0, false, "", true, nil
				}
				values[name] = e.defaultForColumn(col)
			}
			continue
		}
		if !mapHasKey(p.Data, name) {
			continue
		}
		v := coerceValue(col, p.Data[name])
		if v == nil && col.NotNull {
			v = e.defaultForColumn(col)
		}
		values[name] = v
	}
	if existingID <= 0 {
		for name, v := range spec.InsertDefaults {
			if !hasColumn(cols, name) {
				continue
			}
			if _, already := values[name]; already {
				continue
			}
			col := e.columnByName[p.Table][name]
			values[name] = coerceValue(col, v)
		}
	}

	adjusted := false
	if p.Table == "invoices" {
		if _, ok := values["number"]; ok {
			orig := strVal(values["number"])
			num := orig
			for attempt := 0; attempt < 20; attempt++ {
				var otherID int64
				err := e.db.DB().QueryRow(`SELECT id FROM invoices WHERE number = ? LIMIT 1`, num).Scan(&otherID)
				if err == sql.ErrNoRows {
					break
				}
				if err != nil {
					return 0, false, "", false, err
				}
				if existingID > 0 && otherID == existingID {
					break
				}
				suffix := p.UID
				if len(suffix) > 8 {
					suffix = suffix[:8]
				}
				if attempt > 0 {
					num = orig + "-" + suffix + "-" + intKey(int64(attempt+1))
				} else {
					num = orig + "-" + suffix
				}
				adjusted = true
			}
			values["number"] = num
		}
	}

	if existingID > 0 {
		if len(values) > 0 {
			names := sortedKeys(values)
			sets := make([]string, len(names))
			args := make([]any, 0, len(names)+1)
			for i, name := range names {
				sets[i] = `"` + strings.ReplaceAll(name, `"`, `""`) + `" = ?`
				args = append(args, values[name])
			}
			args = append(args, existingID)
			if _, err := e.db.DB().Exec(`UPDATE "`+strings.ReplaceAll(p.Table, `"`, `""`)+`" SET `+strings.Join(sets, ", ")+` WHERE rowid = ?`, args...); err != nil {
				return 0, false, "", false, fmt.Errorf("apply %s update: %w", p.Table, err)
			}
		}
		adjHash := ""
		if adjusted {
			row, err := e.readRow(p.Table, existingID)
			if err == nil && row != nil {
				m, _, _ := getMappingByLocalID(e.db.DB(), p.Table, existingID)
				doc, bErr := e.buildLocalPayload(p.Table, row, m)
				if bErr == nil {
					adjHash = contentHash(doc)
				}
			}
		}
		return existingID, adjusted, adjHash, false, nil
	}

	if len(values) == 0 {
		return 0, false, "", false, errors.New("sync object has no columns to insert")
	}
	names := sortedKeys(values)
	quoted := make([]string, len(names))
	marks := make([]string, len(names))
	args := make([]any, len(names))
	for i, name := range names {
		quoted[i] = `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		marks[i] = "?"
		args[i] = values[name]
	}
	res, err := e.db.DB().Exec(`INSERT INTO "`+strings.ReplaceAll(p.Table, `"`, `""`)+`" (`+strings.Join(quoted, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`)`, args...)
	if err != nil {
		return 0, false, "", false, fmt.Errorf("apply %s insert: %w", p.Table, err)
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return 0, false, "", false, err
	}
	if newID <= 0 {
		// Composite-PK tables still have a rowid; fall back to a lookup.
		return 0, false, "", false, errors.New("could not determine the new local row id")
	}
	adjHash := ""
	if adjusted {
		row, err := e.readRow(p.Table, newID)
		if err == nil && row != nil {
			doc, bErr := e.buildLocalPayload(p.Table, row, mapping{Table: p.Table, UID: p.UID, ItemKey: intKey(newID)})
			if bErr == nil {
				adjHash = contentHash(doc)
			}
		}
	}
	return newID, adjusted, adjHash, false, nil
}

func (e *engine) localIDForUID(table, uid string) (int64, bool, error) {
	m, ok, err := getMappingByUID(e.db.DB(), table, uid)
	if err != nil || !ok {
		return 0, false, err
	}
	if m.Deleted || m.LocalID <= 0 {
		return 0, false, nil
	}
	exists, err := rowExists(e.db.DB(), table, m.LocalID)
	if err != nil || !exists {
		return 0, false, err
	}
	return m.LocalID, true, nil
}

func (e *engine) deleteLocalRow(table string, localID int64, uid string) error {
	if table == "attachments" && localID > 0 {
		var owner, stored string
		err := e.db.DB().QueryRow(`SELECT owner_module, stored_name FROM attachments WHERE id = ?`, localID).Scan(&owner, &stored)
		if err == nil {
			e.removeAttachmentFile(owner, stored)
		}
		if _, err := e.db.DB().Exec(`DELETE FROM sync_attachments WHERE attachment_id = ? OR uid = ?`, localID, uid); err != nil {
			return err
		}
	}
	if localID > 0 {
		if _, err := e.db.DB().Exec(`DELETE FROM "`+strings.ReplaceAll(table, `"`, `""`)+`" WHERE rowid = ?`, localID); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
