package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/modules/business"
	"persona/internal/store"
)

func TestBackupIncludesBudgetRolloverAndPriceHistory(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dataDir, "persona.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	businessSvc := business.NewService(st, dataDir)
	reg := modules.NewRegistry(business.NewModule(businessSvc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st, reg, dataDir, "test")
	svc.now = func() time.Time { return time.Date(2026, 7, 1, 12, 0, 0, 0, time.Local) }
	backupDir := filepath.Join(t.TempDir(), "backups")
	if err := svc.SetFolder(backupDir); err != nil {
		t.Fatal(err)
	}
	if _, err := businessSvc.CreateBudget(business.BudgetInput{Name: "B", Amount: 100, Enabled: true, Rollover: true, WarningPct: 65}); err != nil {
		t.Fatal(err)
	}
	rule, err := businessSvc.CreateRule(business.RecurringRuleInput{
		Name: "Sub", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-08-01",
		AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := businessSvc.UpdateRule(business.RecurringRuleInput{
		ID: rule.ID, Name: "Sub", Kind: "expense", Amount: 15, Frequency: "monthly", NextDate: "2026-08-01",
		AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var data []byte
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			_, _ = rc.Read(make([]byte, 0))
			data, err = io.ReadAll(rc)
			if err != nil {
				_ = rc.Close()
				t.Fatal(err)
			}
			_ = rc.Close()
			break
		}
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.RowCounts["business"] < 4 {
		t.Fatalf("business row count = %d, want at least 4 (budget, rule, 2 history rows)", manifest.RowCounts["business"])
	}
}
