package store

import (
	"path/filepath"
	"testing"
)

func TestCoreMigrationsAndSettings(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	if err := st.MigrateCore(); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	n, err := st.AppliedMigrations()
	if err != nil || n != len(coreMigrations) {
		t.Fatalf("applied = %d, err = %v", n, err)
	}

	if err := st.SetSetting("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("theme", "light"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := st.GetSetting("theme")
	if err != nil || !ok || v != "light" {
		t.Fatalf("got %q, %v, %v", v, ok, err)
	}
	all, err := st.AllSettings()
	if err != nil || all["theme"] != "light" {
		t.Fatalf("all settings = %v, err = %v", all, err)
	}

	mods := []Migration{{
		Version: 1,
		Name:    "demo table",
		SQL:     `CREATE TABLE demo_items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`,
	}}
	if err := st.ApplyModuleMigrations("demo", mods); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyModuleMigrations("demo", mods); err != nil {
		t.Fatalf("second module migrate: %v", err)
	}
	n, _ = st.AppliedMigrations()
	if n != len(coreMigrations)+1 {
		t.Fatalf("applied after module = %d", n)
	}
	if _, err := st.DB().Exec(`INSERT INTO demo_items(name) VALUES('x')`); err != nil {
		t.Fatal(err)
	}
}
