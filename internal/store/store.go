package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Store wraps the local SQLite database.
type Store struct {
	db    *sql.DB
	path  string
	epoch atomic.Uint64
}

func openDB(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_busy_timeout=5000&_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_cache_size=-16000&_temp_store=2", path)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite is a single writer; limiting connections avoids SQLITE_BUSY churn.
	// The single connection also makes total_changes() a reliable write version.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Keep analytics and large list queries fast on multi-year databases.
	_, _ = db.Exec(`PRAGMA temp_store = MEMORY; PRAGMA cache_size = -16000; PRAGMA mmap_size = 134217728;`)
	return db, nil
}

// DataVersion returns a cheap monotonically changing version for cached
// analysis results. total_changes() counts every row written on the single
// connection; epoch separates re-opened/restored database handles.
func (s *Store) DataVersion() uint64 {
	if s == nil || s.db == nil {
		return 0
	}
	var changes int64
	if err := s.db.QueryRow(`SELECT total_changes()`).Scan(&changes); err != nil {
		changes = 0
	}
	epoch := s.epoch.Load()
	if changes < 0 {
		changes = 0
	}
	return (epoch << 48) | (uint64(changes) & ((1 << 48) - 1))
}

// Open opens (or creates) the SQLite database at path.
func Open(path string) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// DB exposes the underlying handle for migrations and module stores.
func (s *Store) DB() *sql.DB { return s.db }

// Epoch returns the reopen/restore generation of the store. It changes whenever
// ReplaceDatabase swaps in a new database handle and never touches SQL.
func (s *Store) Epoch() uint64 {
	if s == nil {
		return 0
	}
	return s.epoch.Load()
}

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// Close closes the database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// ReplaceDatabase closes the open database, swaps in snapshotPath as the new
// database file and reopens the same Store. All services that hold this Store
// pointer keep working with the restored data. Old WAL and SHM files are
// removed so the snapshot is read cleanly.
func (s *Store) ReplaceDatabase(snapshotPath string) error {
	if s == nil || s.path == "" {
		return errors.New("store path is not set")
	}
	if _, err := os.Stat(snapshotPath); err != nil {
		return fmt.Errorf("restored database is missing: %w", err)
	}
	if err := s.db.Close(); err != nil {
		return err
	}
	_ = os.Remove(s.path + "-wal")
	_ = os.Remove(s.path + "-shm")
	tmp := s.path + ".restore.tmp"
	if err := copyFile(snapshotPath, tmp); err != nil {
		_ = os.Remove(tmp)
		if reopenErr := s.reopen(); reopenErr != nil {
			return fmt.Errorf("restore failed (%v) and reopen failed: %w", err, reopenErr)
		}
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		if reopenErr := s.reopen(); reopenErr != nil {
			return fmt.Errorf("restore failed (%v) and reopen failed: %w", err, reopenErr)
		}
		return err
	}
	_ = os.Remove(s.path + "-wal")
	_ = os.Remove(s.path + "-shm")
	if err := s.reopen(); err != nil {
		return err
	}
	return nil
}

func (s *Store) reopen() error {
	db, err := openDB(s.path)
	if err != nil {
		return err
	}
	s.db = db
	s.epoch.Add(1)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// SchemaVersionAt reads the number of applied migrations from a database file
// without changing it.
func SchemaVersionAt(path string) (int, error) {
	uri := "file:" + filepath.ToSlash(path) + "?mode=ro&_busy_timeout=5000"
	db, err := sql.Open("sqlite3", uri)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// now returns the current UTC time as RFC3339.
func now() string { return time.Now().UTC().Format(time.RFC3339) }

// GetSetting returns a setting value and whether it exists.
func (s *Store) GetSetting(key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// SetSetting inserts or updates a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// AllSettings returns every stored setting.
func (s *Store) AllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
