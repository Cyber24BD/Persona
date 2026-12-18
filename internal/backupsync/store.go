package backupsync

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"persona/internal/store"
)

// dbHandle is implemented by both *sql.DB and *sql.Tx.
type dbHandle interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Migrations creates the device-local sync metadata tables.
var Migrations = []store.Migration{
	{
		Version: 1,
		Name:    "backupsync: local object mappings, meta and attachment state",
		SQL: `
CREATE TABLE IF NOT EXISTS sync_local (
	table_name TEXT NOT NULL,
	item_key TEXT NOT NULL,
	local_id INTEGER NOT NULL DEFAULT 0,
	uid TEXT NOT NULL,
	base_hash TEXT NOT NULL DEFAULT '',
	local_hash TEXT NOT NULL DEFAULT '',
	remote_version TEXT NOT NULL DEFAULT '',
	deleted INTEGER NOT NULL DEFAULT 0,
	clock INTEGER NOT NULL DEFAULT 0,
	device_id TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (table_name, item_key)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sync_local_uid ON sync_local(table_name, uid);
CREATE INDEX IF NOT EXISTS idx_sync_local_deleted ON sync_local(table_name, deleted);

CREATE TABLE IF NOT EXISTS sync_meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sync_attachments (
	attachment_id INTEGER PRIMARY KEY,
	uid TEXT NOT NULL UNIQUE,
	sha256 TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending',
	updated_at TEXT NOT NULL DEFAULT ''
);
`,
	},
}

type mapping struct {
	Table         string
	ItemKey       string
	LocalID       int64
	UID           string
	BaseHash      string
	LocalHash     string
	RemoteVersion string
	Deleted       bool
	Clock         int64
	DeviceID      string
	UpdatedAt     string
}

func scanMapping(sc interface{ Scan(dest ...any) error }) (mapping, error) {
	var m mapping
	var deleted int
	err := sc.Scan(&m.Table, &m.ItemKey, &m.LocalID, &m.UID, &m.BaseHash, &m.LocalHash,
		&m.RemoteVersion, &deleted, &m.Clock, &m.DeviceID, &m.UpdatedAt)
	m.Deleted = deleted != 0
	return m, err
}

const mappingColumns = `table_name, item_key, local_id, uid, base_hash, local_hash, remote_version, deleted, clock, device_id, updated_at`

func getMappingByItem(db dbHandle, table, itemKey string) (mapping, bool, error) {
	row := db.QueryRow(`SELECT `+mappingColumns+` FROM sync_local WHERE table_name = ? AND item_key = ?`, table, itemKey)
	m, err := scanMapping(row)
	if err == sql.ErrNoRows {
		return mapping{}, false, nil
	}
	if err != nil {
		return mapping{}, false, err
	}
	return m, true, nil
}

func getMappingByUID(db dbHandle, table, uid string) (mapping, bool, error) {
	row := db.QueryRow(`SELECT `+mappingColumns+` FROM sync_local WHERE table_name = ? AND uid = ?`, table, uid)
	m, err := scanMapping(row)
	if err == sql.ErrNoRows {
		return mapping{}, false, nil
	}
	if err != nil {
		return mapping{}, false, err
	}
	return m, true, nil
}

func getMappingByLocalID(db dbHandle, table string, localID int64) (mapping, bool, error) {
	return getMappingByItem(db, table, intKey(localID))
}

func putMapping(db dbHandle, m mapping) error {
	if m.Table == "" || m.ItemKey == "" || m.UID == "" {
		return errors.New("invalid sync mapping")
	}
	del := 0
	if m.Deleted {
		del = 1
	}
	_, err := db.Exec(`INSERT INTO sync_local(`+mappingColumns+`)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(table_name, item_key) DO UPDATE SET
			local_id = excluded.local_id,
			uid = excluded.uid,
			base_hash = excluded.base_hash,
			local_hash = excluded.local_hash,
			remote_version = excluded.remote_version,
			deleted = excluded.deleted,
			clock = excluded.clock,
			device_id = excluded.device_id,
			updated_at = excluded.updated_at`,
		m.Table, m.ItemKey, m.LocalID, m.UID, m.BaseHash, m.LocalHash, m.RemoteVersion, del, m.Clock, m.DeviceID, m.UpdatedAt)
	return err
}

func deleteMappingByItem(db dbHandle, table, itemKey string) error {
	_, err := db.Exec(`DELETE FROM sync_local WHERE table_name = ? AND item_key = ?`, table, itemKey)
	return err
}

// saveMappingReplacing updates a mapping, moving its primary-key item key when
// the local identity changes (for example when a tombstoned object is
// resurrected as a new local row).
func saveMappingReplacing(db dbHandle, oldItemKey string, m mapping) error {
	if oldItemKey != "" && oldItemKey != m.ItemKey && oldItemKey != m.UID {
		if _, ok, err := getMappingByItem(db, m.Table, oldItemKey); err != nil {
			return err
		} else if ok {
			if err := deleteMappingByItem(db, m.Table, oldItemKey); err != nil {
				return err
			}
		}
	}
	return putMapping(db, m)
}

func rebindMapping(db dbHandle, existing mapping, newItemKey string, newLocalID int64, localDevice string) error {
	// Remove any mapping already pointing at the new local row if it has a
	// different UID. This can happen if a user restored data with stale maps.
	if other, ok, err := getMappingByItem(db, existing.Table, newItemKey); err != nil {
		return err
	} else if ok && other.UID != existing.UID {
		if err := deleteMappingByItem(db, existing.Table, other.ItemKey); err != nil {
			return err
		}
	}
	oldKey := existing.ItemKey
	existing.ItemKey = newItemKey
	existing.LocalID = newLocalID
	existing.Deleted = false
	existing.DeviceID = localDevice
	existing.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return saveMappingReplacing(db, oldKey, existing)
}

func listMappings(db dbHandle, table string) ([]mapping, error) {
	rows, err := db.Query(`SELECT `+mappingColumns+` FROM sync_local WHERE table_name = ? ORDER BY item_key`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []mapping{}
	for rows.Next() {
		m, err := scanMapping(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func listDirtyMappings(db dbHandle) ([]mapping, error) {
	rows, err := db.Query(`SELECT ` + mappingColumns + ` FROM sync_local WHERE local_hash <> base_hash`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []mapping{}
	for rows.Next() {
		m, err := scanMapping(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func resetSyncMetadata(db dbHandle) error {
	if _, err := db.Exec(`DELETE FROM sync_local`); err != nil {
		return err
	}
	if _, err := db.Exec(`DELETE FROM sync_attachments`); err != nil {
		return err
	}
	_, err := db.Exec(`DELETE FROM sync_meta WHERE key IN ('last_sync_at','last_attempt_at','last_error','last_summary','lamport_clock')`)
	return err
}

func getMeta(db dbHandle, key, def string) string {
	var v string
	err := db.QueryRow(`SELECT value FROM sync_meta WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return def
	}
	return v
}

func setMeta(db dbHandle, key, value string) error {
	_, err := db.Exec(`INSERT INTO sync_meta(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

type deviceInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

func loadOrCreateDevice(dataDir string) (deviceInfo, error) {
	dir := filepath.Join(dataDir, "sync")
	path := filepath.Join(dir, "device.json")
	if raw, err := os.ReadFile(path); err == nil {
		var d deviceInfo
		if json.Unmarshal(raw, &d) == nil && validDeviceID(d.ID) {
			if d.Name == "" {
				d.Name = "Persona device"
			}
			return d, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return deviceInfo{}, err
	}
	uid, err := randomUID()
	if err != nil {
		return deviceInfo{}, err
	}
	name, _ := os.Hostname()
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Persona device"
	}
	d := deviceInfo{
		ID:        "dev_" + uid,
		Name:      truncateRunes(name, 80),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return deviceInfo{}, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return deviceInfo{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		// Another writer may have created the file; prefer the existing ID.
		if existingRaw, readErr := os.ReadFile(path); readErr == nil {
			var existing deviceInfo
			if json.Unmarshal(existingRaw, &existing) == nil && validDeviceID(existing.ID) {
				return existing, nil
			}
		}
		return deviceInfo{}, err
	}
	return d, nil
}

func validDeviceID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func intKey(id int64) string {
	return strconv.FormatInt(id, 10)
}

// tableColumns returns the current SQLite column names for a table.
func tableColumns(db dbHandle, table string) ([]string, error) {
	rows, err := db.Query(`PRAGMA table_info("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt any
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

type columnInfo struct {
	Name       string
	Type       string
	NotNull    bool
	DefaultVal any
	PK         bool
}

func tableColumnInfo(db dbHandle, table string) ([]columnInfo, error) {
	rows, err := db.Query(`PRAGMA table_info("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []columnInfo{}
	for rows.Next() {
		var cid int
		var c columnInfo
		var notnull int
		var pk int
		if err := rows.Scan(&cid, &c.Name, &c.Type, &notnull, &c.DefaultVal, &pk); err != nil {
			return nil, err
		}
		c.NotNull = notnull != 0
		c.PK = pk != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func tableExists(db dbHandle, table string) (bool, error) {
	var name string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func columnSet(cols []string) map[string]bool {
	out := make(map[string]bool, len(cols))
	for _, c := range cols {
		out[c] = true
	}
	return out
}

func rowExists(db dbHandle, table string, rowid int64) (bool, error) {
	var one int
	err := db.QueryRow(`SELECT 1 FROM "`+strings.ReplaceAll(table, `"`, `""`)+`" WHERE rowid = ?`, rowid).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
