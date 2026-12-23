package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/store"
)

func TestStoredAttachmentPathAndSizeAreBounded(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st, dir)
	reg := modules.NewRegistry(NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	n, err := svc.CreateNote(NoteInput{Title: "Bounded"})
	if err != nil {
		t.Fatal(err)
	}

	// A tampered stored_name with traversal components must not escape the
	// notes attachment directory for reads, listing or deletes.
	attachDir := filepath.Join(dir, "attachments", "notes")
	if err := os.MkdirAll(attachDir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "attachments", "outside.txt")
	if err := os.WriteFile(outside, []byte("outside secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := "2026-06-01T00:00:00Z"
	res, err := st.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('notes', ?, 'evil.txt', '../../outside.txt', 'text/plain', 14, 'deadbeef', ?)`,
		n.ID, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	attID, _ := res.LastInsertId()
	if _, err := svc.GetAttachmentData(attID); err == nil {
		t.Fatal("tampered stored_name should not read a file outside the notes folder")
	}
	detail, err := svc.GetNote(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Attachments) != 1 || !detail.Attachments[0].Pending {
		t.Fatalf("tampered attachment should be listed as pending: %+v", detail.Attachments)
	}
	if err := svc.DeleteAttachment(attID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("DeleteAttachment removed a file outside the notes folder: %v", err)
	}

	// A file larger than the 25 MB limit is rejected before reading it all.
	bigName := "0123456789abcdef0123456789abcdef.bin"
	bigPath := filepath.Join(attachDir, bigName)
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxAttachmentBytes + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	res, err = st.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('notes', ?, 'big.bin', ?, 'application/octet-stream', ?, 'deadbeef', ?)`,
		n.ID, bigName, maxAttachmentBytes+1, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	bigID, _ := res.LastInsertId()
	if _, err := svc.GetAttachmentData(bigID); err == nil || !strings.Contains(err.Error(), "25 MB") {
		t.Fatalf("oversized attachment read error = %v", err)
	}
}
