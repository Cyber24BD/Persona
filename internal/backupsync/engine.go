package backupsync

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"persona/internal/store"
)

// engine runs one sync cycle against a provider.
type engine struct {
	svc       *Service
	db        *store.Store
	dataDir   string
	attachDir string

	syncKey string
	spaceID string
	encKey  []byte
	device  deviceInfo
	remote  Remote

	lamport        int64
	tables         map[string]bool
	columns        map[string][]columnInfo
	columnByName   map[string]map[string]columnInfo
	localOnly      map[string]map[string]bool
	newPristine    map[string]bool
	binding        map[string]bool
	touchedModules map[string]map[int64]bool
	summary        Summary
	firstAttemptAt time.Time
}

func newEngine(svc *Service, remote Remote) (*engine, error) {
	syncKey, err := svc.storedSyncKey()
	if err != nil {
		return nil, err
	}
	if syncKey == "" {
		return nil, errors.New("create or enter a Sync Key first")
	}
	syncKey, err = NormalizeSyncKey(syncKey)
	if err != nil {
		return nil, err
	}
	device, err := loadOrCreateDevice(svc.dataDir)
	if err != nil {
		return nil, fmt.Errorf("could not load this device's sync identity: %w", err)
	}
	e := &engine{
		svc:            svc,
		db:             svc.db,
		dataDir:        svc.dataDir,
		attachDir:      svc.attachDir,
		syncKey:        syncKey,
		spaceID:        DeriveSpaceID(syncKey),
		encKey:         DeriveEncryptionKey(syncKey, DeriveSpaceID(syncKey)),
		device:         device,
		remote:         remote,
		tables:         map[string]bool{},
		columns:        map[string][]columnInfo{},
		columnByName:   map[string]map[string]columnInfo{},
		localOnly:      map[string]map[string]bool{},
		newPristine:    map[string]bool{},
		binding:        map[string]bool{},
		touchedModules: map[string]map[int64]bool{},
		firstAttemptAt: svc.now(),
	}
	if raw := getMeta(e.db.DB(), "lamport_clock", ""); raw != "" {
		e.lamport, _ = strconv.ParseInt(raw, 10, 64)
	}
	if err := e.ensureSpaceIdentity(); err != nil {
		return nil, err
	}
	if err := e.loadSchema(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *engine) ensureSpaceIdentity() error {
	stored := getMeta(e.db.DB(), "space_id", "")
	if stored == e.spaceID {
		return nil
	}
	if stored != "" {
		if err := resetSyncMetadata(e.db.DB()); err != nil {
			return err
		}
		e.lamport = 0
	}
	return setMeta(e.db.DB(), "space_id", e.spaceID)
}

func (e *engine) loadSchema() error {
	for _, spec := range specList {
		exists, err := tableExists(e.db.DB(), spec.Name)
		if err != nil {
			return err
		}
		e.tables[spec.Name] = exists
		if !exists {
			continue
		}
		cols, err := tableColumnInfo(e.db.DB(), spec.Name)
		if err != nil {
			return err
		}
		e.columns[spec.Name] = cols
		byName := make(map[string]columnInfo, len(cols))
		for _, c := range cols {
			byName[c.Name] = c
		}
		e.columnByName[spec.Name] = byName
		e.localOnly[spec.Name] = spec.LocalOnlySet()
	}
	return nil
}

func (e *engine) nowRFC() string { return e.svc.now().UTC().Format(time.RFC3339) }

func (e *engine) nextClock() int64 {
	now := e.svc.now().UnixMilli()
	next := e.lamport + 1
	if now > next {
		next = now
	}
	e.lamport = next
	_ = setMeta(e.db.DB(), "lamport_clock", strconv.FormatInt(next, 10))
	return next
}

func (e *engine) observeClock(v int64) {
	if v > e.lamport {
		e.lamport = v
		_ = setMeta(e.db.DB(), "lamport_clock", strconv.FormatInt(v, 10))
	}
}

func (e *engine) markTouched(module string, id int64) {
	if module == "" {
		module = "core"
	}
	if e.touchedModules[module] == nil {
		e.touchedModules[module] = map[int64]bool{}
	}
	if id > 0 {
		e.touchedModules[module][id] = true
	}
}

func (e *engine) takeTouched() map[string][]int64 {
	out := map[string][]int64{}
	for mod, ids := range e.touchedModules {
		list := make([]int64, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
		out[mod] = list
	}
	e.touchedModules = map[string]map[int64]bool{}
	return out
}

type localRow struct {
	RowID  int64
	Values map[string]any
}

func scanRowValues(scan func(dest ...any) error, cols []string, rowidDest *int64) (map[string]any, error) {
	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}
	dest := make([]any, 0, len(cols)+1)
	if rowidDest != nil {
		dest = append(dest, rowidDest)
	}
	dest = append(dest, ptrs...)
	if err := scan(dest...); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(cols))
	for i, c := range cols {
		v := values[i]
		if b, ok := v.([]byte); ok {
			v = string(b)
		}
		out[c] = v
	}
	return out, nil
}

func (e *engine) readRows(table string) ([]localRow, error) {
	if !e.tables[table] {
		return nil, nil
	}
	cols := make([]string, 0, len(e.columns[table]))
	for _, c := range e.columns[table] {
		cols = append(cols, c.Name)
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = `"` + strings.ReplaceAll(c, `"`, `""`) + `"`
	}
	query := `SELECT rowid, ` + strings.Join(quoted, ", ") + ` FROM "` + strings.ReplaceAll(table, `"`, `""`) + `" ORDER BY rowid`
	rows, err := e.db.DB().Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []localRow{}
	for rows.Next() {
		var rowid int64
		vals, err := scanRowValues(rows.Scan, cols, &rowid)
		if err != nil {
			return nil, err
		}
		out = append(out, localRow{RowID: rowid, Values: vals})
	}
	return out, rows.Err()
}

func (e *engine) readRow(table string, rowid int64) (map[string]any, error) {
	if !e.tables[table] {
		return nil, nil
	}
	cols := make([]string, 0, len(e.columns[table]))
	for _, c := range e.columns[table] {
		cols = append(cols, c.Name)
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = `"` + strings.ReplaceAll(c, `"`, `""`) + `"`
	}
	query := `SELECT ` + strings.Join(quoted, ", ") + ` FROM "` + strings.ReplaceAll(table, `"`, `""`) + `" WHERE rowid = ?`
	row := e.db.DB().QueryRow(query, rowid)
	vals, err := scanRowValues(row.Scan, cols, nil)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return vals, nil
}

// ensureLocalUID returns the sync UID for a local row, creating its identity
// mapping if needed. It is used to turn local foreign keys into global refs.
func (e *engine) ensureLocalUID(table string, localID int64) (string, error) {
	if localID <= 0 || !e.tables[table] {
		return "", nil
	}
	if m, ok, err := getMappingByLocalID(e.db.DB(), table, localID); err != nil {
		return "", err
	} else if ok && !m.Deleted {
		return m.UID, nil
	}
	row, err := e.readRow(table, localID)
	if err != nil || row == nil {
		return "", err
	}
	m, err := e.ensureMappingForRow(table, localID, row)
	if err != nil {
		return "", err
	}
	return m.UID, nil
}

// localIDToUID resolves a local row id to its global UID if the row exists.
func (e *engine) localIDToUID(table string, localID int64) (string, error) {
	if localID <= 0 {
		return "", nil
	}
	exists, err := rowExists(e.db.DB(), table, localID)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", nil
	}
	return e.ensureLocalUID(table, localID)
}

func (e *engine) resolveNaturalUID(table string, localID int64) (string, error) {
	return e.localIDToUID(table, localID)
}

func (e *engine) ensureMappingForRow(table string, rowid int64, row map[string]any) (mapping, error) {
	spec := specFor(table)
	if spec == nil {
		return mapping{}, errors.New("unsupported sync table")
	}
	itemKey := intKey(rowid)
	if m, ok, err := getMappingByItem(e.db.DB(), table, itemKey); err != nil {
		return mapping{}, err
	} else if ok {
		if m.Deleted {
			oldKey := m.ItemKey
			m.Deleted = false
			m.LocalID = rowid
			m.BaseHash = ""
			m.LocalHash = ""
			m.Clock = 0
			m.DeviceID = e.device.ID
			m.UpdatedAt = e.nowRFC()
			if err := saveMappingReplacing(e.db.DB(), oldKey, m); err != nil {
				return mapping{}, err
			}
		}
		return m, nil
	}

	guardKey := table + "|" + itemKey
	if e.binding[guardKey] {
		return mapping{}, errors.New("cyclic natural key dependency")
	}
	e.binding[guardKey] = true
	defer delete(e.binding, guardKey)

	seedName, pristine := "", false
	if spec.Seed != nil {
		seedName, pristine = spec.Seed(rowid, row)
	}
	candidate := ""
	if seedName != "" {
		candidate = deterministicUID("seed:"+table, seedName)
	} else if spec.Natural != nil {
		naturalKey, err := spec.Natural(row, e.resolveNaturalUID)
		if err != nil {
			return mapping{}, err
		}
		if naturalKey != "" {
			candidate = deterministicUID("natural:"+table, naturalKey)
		}
	}

	now := e.nowRFC()
	if candidate != "" {
		if existing, ok, err := getMappingByUID(e.db.DB(), table, candidate); err != nil {
			return mapping{}, err
		} else if ok {
			if existing.Deleted {
				oldKey := existing.ItemKey
				existing.Deleted = false
				existing.ItemKey = itemKey
				existing.LocalID = rowid
				existing.BaseHash = ""
				existing.LocalHash = ""
				existing.Clock = 0
				existing.DeviceID = e.device.ID
				existing.UpdatedAt = now
				if err := saveMappingReplacing(e.db.DB(), oldKey, existing); err != nil {
					return mapping{}, err
				}
				return existing, nil
			}
			if existing.ItemKey != itemKey {
				// If the old local row is gone, this is the same logical object
				// re-created locally (for example after a restore). Rebind it
				// instead of creating a duplicate identity.
				stillThere, exErr := rowExists(e.db.DB(), table, existing.LocalID)
				if exErr != nil {
					return mapping{}, exErr
				}
				if !stillThere {
					oldKey := existing.ItemKey
					existing.ItemKey = itemKey
					existing.LocalID = rowid
					existing.LocalHash = ""
					existing.UpdatedAt = now
					if err := saveMappingReplacing(e.db.DB(), oldKey, existing); err != nil {
						return mapping{}, err
					}
					return existing, nil
				}
			}
			// The natural key is already owned by another live local row.
			candidate = ""
		}
	}
	if candidate == "" {
		uid, err := randomUID()
		if err != nil {
			return mapping{}, err
		}
		candidate = uid
	}
	m := mapping{
		Table:     table,
		ItemKey:   itemKey,
		LocalID:   rowid,
		UID:       candidate,
		UpdatedAt: now,
	}
	if seedName != "" && pristine {
		e.newPristine[table+"|"+itemKey] = true
	}
	if err := putMapping(e.db.DB(), m); err != nil {
		return mapping{}, err
	}
	return m, nil
}

// buildLocalPayload creates the payload for a local row (or setting) using
// the current local data and the row's mapping.
func (e *engine) buildLocalPayload(table string, row map[string]any, m mapping) (payloadDoc, error) {
	p := payloadDoc{
		V:      payloadFormatVersion,
		Table:  table,
		UID:    m.UID,
		Clock:  m.Clock,
		Device: m.DeviceID,
		Data:   map[string]any{},
		Refs:   map[string]*string{},
	}
	if table == "settings" {
		key := strVal(row["key"])
		p.Data["key"] = key
		p.Data["value"] = strVal(row["value"])
		return p, nil
	}
	spec := specFor(table)
	if spec == nil {
		return payloadDoc{}, errors.New("unsupported sync table")
	}
	refMap := spec.RefMap()
	localOnly := spec.LocalOnlySet()
	for _, col := range e.columns[table] {
		name := col.Name
		if name == "id" || localOnly[name] {
			continue
		}
		if ref, isRef := refMap[name]; isRef {
			uid, err := e.localRefUID(row, ref, table)
			if err != nil {
				return payloadDoc{}, err
			}
			p.Refs[name] = normalizeRefUID(uid)
			continue
		}
		v := row[name]
		if b, ok := v.([]byte); ok {
			v = string(b)
		}
		p.Data[name] = v
	}
	return p, nil
}

// refTargetTable returns the table owning a polymorphic reference.
// Attachments use the legacy owner_module label "skills" for certificate rows.
func refTargetTable(sourceTable string, ref RefSpec, module string) string {
	m := strings.ToLower(strings.TrimSpace(module))
	if sourceTable == "attachments" && ref.Column == "owner_id" {
		switch m {
		case "skills":
			return "skill_certificates"
		case "business_money":
			return "money_entries"
		case "notes":
			return "notes"
		}
	}
	return polymorphicTable(m)
}

func (e *engine) localRefUID(row map[string]any, ref RefSpec, sourceTable string) (string, error) {
	raw := intVal(row[ref.Column])
	if raw <= 0 {
		return "", nil
	}
	target := ref.Table
	if ref.Kind == RefPolymorphic {
		module := strVal(row[ref.ModuleColumn])
		target = refTargetTable(sourceTable, ref, module)
		if target == "" {
			return "", nil
		}
	}
	if target == "" || !e.tables[target] {
		return "", nil
	}
	return e.localIDToUID(target, raw)
}

func (e *engine) tableModule(table string, row map[string]any) string {
	spec := specFor(table)
	if spec == nil {
		return "core"
	}
	if spec.Module != "" {
		return spec.Module
	}
	if table == "attachments" && row != nil {
		if owner := strVal(row["owner_module"]); owner != "" {
			if owner == "business_money" {
				return "business"
			}
			return owner
		}
	}
	return "core"
}

// scanLocal aligns local tables with sync_local mappings, detects local
// changes and deletions, assigns Lamport clocks and refreshes attachment state.
func (e *engine) scanLocal() error {
	e.newPristine = map[string]bool{}
	// Phase 1: ensure every local row/setting has an identity mapping.
	if e.tables["settings"] {
		rows, err := e.db.DB().Query(`SELECT key, value FROM settings`)
		if err != nil {
			return err
		}
		type kv struct{ key, value string }
		list := []kv{}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return err
			}
			if isSyncableSettingKey(k) {
				list = append(list, kv{k, v})
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, item := range list {
			if err := e.ensureSettingMapping(item.key); err != nil {
				return err
			}
		}
	}
	for _, table := range tableOrder {
		if table == "settings" || !e.tables[table] {
			continue
		}
		rows, err := e.readRows(table)
		if err != nil {
			return err
		}
		for _, row := range rows {
			spec := specFor(table)
			if spec != nil && spec.CanSync != nil && !spec.CanSync(row.Values) {
				continue
			}
			if _, err := e.ensureMappingForRow(table, row.RowID, row.Values); err != nil {
				return err
			}
		}
	}

	// Phase 2: compute content hashes, detect changes and deletions.
	for _, table := range tableOrder {
		if !e.tables[table] {
			continue
		}
		if table == "settings" {
			if err := e.scanSettingsPhase2(); err != nil {
				return err
			}
			continue
		}
		if err := e.scanTablePhase2(table); err != nil {
			return err
		}
	}
	if err := e.refreshAttachmentSync(); err != nil {
		return err
	}
	return nil
}

func (e *engine) ensureSettingMapping(key string) error {
	if m, ok, err := getMappingByItem(e.db.DB(), "settings", key); err != nil {
		return err
	} else if ok {
		if m.Deleted {
			oldKey := m.ItemKey
			m.Deleted = false
			m.LocalID = 0
			m.BaseHash = ""
			m.LocalHash = ""
			m.Clock = 0
			m.DeviceID = e.device.ID
			m.UpdatedAt = e.nowRFC()
			return saveMappingReplacing(e.db.DB(), oldKey, m)
		}
		return nil
	}
	uid := deterministicSettingUID(key)
	if existing, ok, err := getMappingByUID(e.db.DB(), "settings", uid); err != nil {
		return err
	} else if ok {
		if existing.Deleted {
			oldKey := existing.ItemKey
			existing.Deleted = false
			existing.ItemKey = key
			existing.LocalID = 0
			existing.BaseHash = ""
			existing.LocalHash = ""
			existing.Clock = 0
			existing.DeviceID = e.device.ID
			existing.UpdatedAt = e.nowRFC()
			return saveMappingReplacing(e.db.DB(), oldKey, existing)
		}
		// Stale or conflicting active mapping for the same setting UID.
		if existing.ItemKey != key {
			if err := deleteMappingByItem(e.db.DB(), "settings", existing.ItemKey); err != nil {
				return err
			}
		} else {
			return nil
		}
	}
	return putMapping(e.db.DB(), mapping{
		Table:     "settings",
		ItemKey:   key,
		LocalID:   0,
		UID:       uid,
		UpdatedAt: e.nowRFC(),
	})
}

func (e *engine) scanSettingsPhase2() error {
	seen := map[string]bool{}
	rows, err := e.db.DB().Query(`SELECT key, value FROM settings`)
	if err != nil {
		return err
	}
	type kv struct{ key, value string }
	list := []kv{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return err
		}
		if isSyncableSettingKey(k) {
			list = append(list, kv{k, v})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range list {
		m, ok, err := getMappingByItem(e.db.DB(), "settings", item.key)
		if err != nil {
			return err
		}
		if !ok {
			if err := e.ensureSettingMapping(item.key); err != nil {
				return err
			}
			m, _, err = getMappingByItem(e.db.DB(), "settings", item.key)
			if err != nil {
				return err
			}
		}
		p, err := e.buildLocalPayload("settings", map[string]any{"key": item.key, "value": item.value}, m)
		if err != nil {
			return err
		}
		hash := contentHash(p)
		changed := false
		switch {
		case m.Deleted:
			m.Deleted = false
			m.BaseHash = ""
			m.LocalHash = hash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			changed = true
		case m.LocalHash == "" && m.BaseHash == "":
			m.LocalHash = hash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			changed = true
		case m.LocalHash != hash:
			m.LocalHash = hash
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			changed = true
		}
		if changed {
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return err
			}
		}
		seen[item.key] = true
	}
	all, err := listMappings(e.db.DB(), "settings")
	if err != nil {
		return err
	}
	for _, m := range all {
		if m.Deleted || seen[m.ItemKey] || !isSyncableSettingKey(m.ItemKey) {
			continue
		}
		m.Deleted = true
		m.LocalID = 0
		m.LocalHash = tombstoneHash("settings", m.UID)
		m.Clock = e.nextClock()
		m.DeviceID = e.device.ID
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return err
		}
	}
	return nil
}

func (e *engine) scanTablePhase2(table string) error {
	rows, err := e.readRows(table)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	spec := specFor(table)
	for _, row := range rows {
		if spec != nil && spec.CanSync != nil && !spec.CanSync(row.Values) {
			continue
		}
		itemKey := intKey(row.RowID)
		m, ok, err := getMappingByItem(e.db.DB(), table, itemKey)
		if err != nil {
			return err
		}
		if !ok {
			m, err = e.ensureMappingForRow(table, row.RowID, row.Values)
			if err != nil {
				return err
			}
		}
		p, err := e.buildLocalPayload(table, row.Values, m)
		if err != nil {
			return err
		}
		hash := contentHash(p)
		changed := false
		switch {
		case m.Deleted:
			m.Deleted = false
			m.BaseHash = ""
			m.LocalHash = hash
			m.LocalID = row.RowID
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			changed = true
		case m.LocalHash == "" && m.BaseHash == "":
			m.LocalID = row.RowID
			m.LocalHash = hash
			if e.newPristine[table+"|"+itemKey] {
				m.BaseHash = hash
				m.Clock = 0
				m.DeviceID = ""
				delete(e.newPristine, table+"|"+itemKey)
				changed = true
			} else {
				m.Clock = e.nextClock()
				m.DeviceID = e.device.ID
				changed = true
			}
		case m.LocalHash != hash:
			m.LocalHash = hash
			m.LocalID = row.RowID
			m.Clock = e.nextClock()
			m.DeviceID = e.device.ID
			changed = true
		}
		if changed {
			m.UpdatedAt = e.nowRFC()
			if err := putMapping(e.db.DB(), m); err != nil {
				return err
			}
		}
		seen[itemKey] = true
	}
	all, err := listMappings(e.db.DB(), table)
	if err != nil {
		return err
	}
	for _, m := range all {
		if m.Deleted || seen[m.ItemKey] || strings.HasPrefix(m.ItemKey, "uid:") {
			continue
		}
		m.Deleted = true
		m.LocalID = 0
		m.LocalHash = tombstoneHash(table, m.UID)
		m.Clock = e.nextClock()
		m.DeviceID = e.device.ID
		m.UpdatedAt = e.nowRFC()
		if err := putMapping(e.db.DB(), m); err != nil {
			return err
		}
	}
	return nil
}

// rawJSONNumber converts json-decoded numbers for storage based on the local
// column affinity.
func coerceValue(col columnInfo, v any) any {
	if v == nil {
		return nil
	}
	t := strings.ToUpper(col.Type)
	switch {
	case strings.Contains(t, "INT"):
		switch tv := v.(type) {
		case float64:
			return int64(tv)
		case int64:
			return tv
		case string:
			n, err := strconv.ParseInt(strings.TrimSpace(tv), 10, 64)
			if err == nil {
				return n
			}
			return int64(0)
		case bool:
			if tv {
				return int64(1)
			}
			return int64(0)
		}
	case strings.Contains(t, "REAL"), strings.Contains(t, "NUM"), strings.Contains(t, "FLOA"), strings.Contains(t, "DOUB"):
		switch tv := v.(type) {
		case float64:
			return tv
		case int64:
			return float64(tv)
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(tv), 64)
			if err == nil {
				return f
			}
			return float64(0)
		case bool:
			if tv {
				return float64(1)
			}
			return float64(0)
		}
	default:
		switch tv := v.(type) {
		case string:
			return tv
		case float64:
			return strconv.FormatFloat(tv, 'f', -1, 64)
		case int64:
			return strconv.FormatInt(tv, 10)
		case bool:
			if tv {
				return "1"
			}
			return "0"
		}
	}
	return v
}

func (e *engine) defaultForColumn(col columnInfo) any {
	if col.DefaultVal != nil {
		switch dv := col.DefaultVal.(type) {
		case string:
			d := strings.TrimSpace(dv)
			if len(d) >= 2 && d[0] == '\'' && d[len(d)-1] == '\'' {
				return strings.ReplaceAll(d[1:len(d)-1], "''", "'")
			}
			if d == "" || strings.EqualFold(d, "NULL") {
				return nil
			}
			return coerceValue(col, d)
		default:
			return coerceValue(col, dv)
		}
	}
	if !col.NotNull {
		return nil
	}
	t := strings.ToUpper(col.Type)
	if strings.Contains(t, "INT") || strings.Contains(t, "REAL") || strings.Contains(t, "NUM") || strings.Contains(t, "FLOA") || strings.Contains(t, "DOUB") {
		return int64(0)
	}
	return ""
}

func hasColumn(cols []columnInfo, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}

func mapHasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func debugPayload(p payloadDoc) string {
	raw, _ := json.Marshal(p)
	return string(raw)
}
