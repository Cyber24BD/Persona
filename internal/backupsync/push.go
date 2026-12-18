package backupsync

import (
	"context"
	"errors"
	"strings"
	"time"
)

// pushDirty uploads every locally changed object. It returns conflict=true
// when a provider compare-and-swap failed and the cycle should be retried.
func (e *engine) pushDirty(ctx context.Context) (bool, error) {
	for _, table := range tableOrder {
		if !e.tables[table] {
			continue
		}
		mappings, err := listMappings(e.db.DB(), table)
		if err != nil {
			return false, err
		}
		for _, m := range mappings {
			if m.LocalHash == m.BaseHash {
				continue
			}
			if err := ctx.Err(); err != nil {
				return false, err
			}
			updated, payload, ok, err := e.currentPushPayload(table, m)
			if err != nil {
				return false, err
			}
			if !ok {
				continue
			}
			raw, err := encodePayload(payload)
			if err != nil {
				return false, err
			}
			key := spaceObjectKey(e.spaceID, table, updated.UID)
			enc, err := encryptObject(e.encKey, e.spaceID, key, raw)
			if err != nil {
				return false, err
			}
			version, err := e.remote.PutObject(ctx, key, enc, updated.RemoteVersion)
			if err != nil {
				if errors.Is(err, ErrConflict) {
					return true, nil
				}
				return false, err
			}
			version = strings.TrimSpace(version)
			if version == "" {
				version = "1"
			}
			updated.RemoteVersion = version
			updated.BaseHash = updated.LocalHash
			updated.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), updated); err != nil {
				return false, err
			}
			if updated.Deleted {
				e.summary.Deleted++
			} else {
				e.summary.Pushed++
			}
		}
	}
	return false, nil
}

// currentPushPayload builds the freshest payload for a dirty mapping and
// updates the mapping's local hash/clock if the local row changed after the
// scan phase.
func (e *engine) currentPushPayload(table string, m mapping) (mapping, payloadDoc, bool, error) {
	if table == "settings" {
		var value string
		err := e.db.DB().QueryRow(`SELECT value FROM settings WHERE key = ?`, m.ItemKey).Scan(&value)
		if err != nil {
			if !m.Deleted {
				// The row vanished after the scan; scanLocal will mark it.
				return m, payloadDoc{}, false, nil
			}
			p := payloadDoc{V: payloadFormatVersion, Table: "settings", UID: m.UID, Clock: m.Clock, Device: m.DeviceID, Deleted: true}
			return m, p, true, nil
		}
		if m.Deleted {
			m.Deleted = false
			m.BaseHash = ""
			m.LocalHash = ""
		}
		p := payloadDoc{
			V: payloadFormatVersion, Table: "settings", UID: m.UID,
			Clock: m.Clock, Device: m.DeviceID,
			Data: map[string]any{"key": m.ItemKey, "value": value},
		}
		hash := contentHash(p)
		if hash != m.LocalHash {
			m.LocalHash = hash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return m, payloadDoc{}, false, err
			}
		}
		p.Clock = m.Clock
		p.Device = m.DeviceID
		return m, p, true, nil
	}

	if m.Deleted {
		p := payloadDoc{V: payloadFormatVersion, Table: table, UID: m.UID, Clock: m.Clock, Device: m.DeviceID, Deleted: true}
		return m, p, true, nil
	}
	row, err := e.readRow(table, m.LocalID)
	if err != nil {
		return m, payloadDoc{}, false, err
	}
	if row == nil {
		return m, payloadDoc{}, false, nil
	}
	p, err := e.buildLocalPayload(table, row, m)
	if err != nil {
		return m, payloadDoc{}, false, err
	}
	hash := contentHash(p)
	if hash != m.LocalHash {
		m.LocalHash = hash
		m.Clock = e.nextClock()
		m.DeviceID = e.device.ID
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return m, payloadDoc{}, false, err
		}
		p.Clock = m.Clock
		p.Device = m.DeviceID
	}
	return m, p, true, nil
}

// redact replaces known secrets in error text before it is shown or stored.
func redactSecrets(msg string, secrets ...string) string {
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if len(s) < 4 {
			continue
		}
		msg = strings.ReplaceAll(msg, s, "***")
	}
	return msg
}

// shortTime is used for summaries in tests and logs.
func shortTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
