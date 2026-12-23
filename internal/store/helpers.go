package store

import (
	"database/sql"
	"strings"
	"time"
)

// DBTX is the query interface shared by *sql.DB and *sql.Tx.
type DBTX interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Activity is one row of the core activity log.
type Activity struct {
	ID           int64  `json:"id"`
	EntityModule string `json:"entityModule"`
	EntityID     int64  `json:"entityId"`
	Kind         string `json:"kind"`
	Message      string `json:"message"`
	Actor        string `json:"actor"`
	CreatedAt    string `json:"createdAt"`
}

// SetEntityTags replaces all tags linked to one entity. Empty names and
// duplicate names (case-insensitive) are ignored.
func SetEntityTags(db DBTX, module string, entityID int64, names []string) error {
	if _, err := db.Exec(`DELETE FROM tag_links WHERE entity_module = ? AND entity_id = ?`, module, entityID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := db.Exec(`INSERT INTO tags(name) VALUES(?) ON CONFLICT(name) DO NOTHING`, name); err != nil {
			return err
		}
		var tagID int64
		if err := db.QueryRow(`SELECT id FROM tags WHERE name = ?`, name).Scan(&tagID); err != nil {
			return err
		}
		if _, err := db.Exec(
			`INSERT OR IGNORE INTO tag_links(tag_id, entity_module, entity_id) VALUES(?, ?, ?)`,
			tagID, module, entityID,
		); err != nil {
			return err
		}
	}
	return nil
}

// EntityTags returns the tag names linked to one entity.
func EntityTags(db DBTX, module string, entityID int64) ([]string, error) {
	rows, err := db.Query(
		`SELECT t.name FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
		 WHERE tl.entity_module = ? AND tl.entity_id = ? ORDER BY t.name`,
		module, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// EntityTagsForModule returns tag names grouped by entity id for one module.
func EntityTagsForModule(db DBTX, module string) (map[int64][]string, error) {
	rows, err := db.Query(
		`SELECT tl.entity_id, t.name FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
		 WHERE tl.entity_module = ? ORDER BY t.name`,
		module,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], name)
	}
	return out, rows.Err()
}

// EntityTagsForIDs returns tag names grouped by entity id for a set of module
// entities. It avoids loading tags for the whole module when only a page of
// rows is being hydrated.
func EntityTagsForIDs(db DBTX, module string, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	const chunkSize = 400
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk)+1)
		args = append(args, module)
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := db.Query(
			`SELECT tl.entity_id, t.name FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			 WHERE tl.entity_module = ? AND tl.entity_id IN (`+placeholders+`) ORDER BY t.name`,
			args...,
		)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[id] = append(out[id], name)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

// DeleteEntityTags removes all tag links for one entity.
func DeleteEntityTags(db DBTX, module string, entityID int64) error {
	_, err := db.Exec(`DELETE FROM tag_links WHERE entity_module = ? AND entity_id = ?`, module, entityID)
	return err
}

// ListTags returns every known tag name.
func (s *Store) ListTags() ([]string, error) {
	rows, err := s.db.Query(`SELECT name FROM tags ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// LogActivity writes one activity row.
func LogActivity(db DBTX, module string, entityID int64, kind, message, actor string) error {
	if actor == "" {
		actor = "user"
	}
	_, err := db.Exec(
		`INSERT INTO activity_log(entity_module, entity_id, kind, message, actor, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		module, entityID, kind, message, actor, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

// ListActivity returns the newest activity rows for one entity.
func (s *Store) ListActivity(module string, entityID int64, limit int) ([]Activity, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(
		`SELECT id, entity_module, entity_id, kind, message, actor, created_at
		 FROM activity_log WHERE entity_module = ? AND entity_id = ?
		 ORDER BY id DESC LIMIT ?`,
		module, entityID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.EntityModule, &a.EntityID, &a.Kind, &a.Message, &a.Actor, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
