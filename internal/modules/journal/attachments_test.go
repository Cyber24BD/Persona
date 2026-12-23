package journal_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/journal"
	"persona/internal/store"
)

type attachEnv struct {
	svc  *journal.Service
	st   *store.Store
	data string
}

func newAttachEnv(t *testing.T, withDir bool) *attachEnv {
	t.Helper()
	base := t.TempDir()
	st, err := store.Open(filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := journal.NewService(st)
	reg := modules.NewRegistry(journal.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(base, "data")
	if withDir {
		svc.SetDataDir(dataDir)
	}
	return &attachEnv{svc: svc, st: st, data: dataDir}
}

func mustSaveEntry(t *testing.T, svc *journal.Service, date, title string) journal.Entry {
	t.Helper()
	e, err := svc.SaveEntry(journal.EntryInput{Date: date, Title: title, Mood: 3, ReflectionMD: "Wrote something."})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestJournalAttachmentsRequireDataDir(t *testing.T) {
	env := newAttachEnv(t, false)
	e := mustSaveEntry(t, env.svc, "2026-12-20", "No storage")
	b64 := base64.StdEncoding.EncodeToString([]byte("audio bytes"))

	if _, err := env.svc.AddAttachment(e.ID, "memo.webm", "audio/webm", b64); err == nil || !strings.Contains(err.Error(), "data directory") {
		t.Fatalf("expected data dir error, got %v", err)
	}
	if _, err := env.svc.ListAttachments(e.ID); err == nil || !strings.Contains(err.Error(), "data directory") {
		t.Fatalf("expected data dir error, got %v", err)
	}
	if _, err := env.svc.GetAttachmentData(1); err == nil || !strings.Contains(err.Error(), "data directory") {
		t.Fatalf("expected data dir error, got %v", err)
	}
	if err := env.svc.DeleteAttachment(1); err == nil || !strings.Contains(err.Error(), "data directory") {
		t.Fatalf("expected data dir error, got %v", err)
	}
	// Existing entry reads still work and attachments are a non-nil empty list.
	got, err := env.svc.GetEntry(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attachments == nil || len(got.Attachments) != 0 {
		t.Fatalf("attachments = %#v", got.Attachments)
	}
}

func TestJournalAttachmentsCRUDAndValidation(t *testing.T) {
	env := newAttachEnv(t, true)
	e := mustSaveEntry(t, env.svc, "2026-12-20", "Voice day")
	audio := []byte("fake-webm-audio-payload")
	b64 := base64.StdEncoding.EncodeToString(audio)

	if _, err := env.svc.AddAttachment(e.ID, "empty.webm", "audio/webm", ""); err == nil {
		t.Fatal("expected empty payload error")
	}
	if _, err := env.svc.AddAttachment(e.ID, "bad.webm", "audio/webm", "!!!not base64!!!"); err == nil {
		t.Fatal("expected invalid base64 error")
	}
	if _, err := env.svc.AddAttachment(e.ID, "text.txt", "text/plain", base64.StdEncoding.EncodeToString([]byte("x"))); err == nil || !strings.Contains(err.Error(), "audio") {
		t.Fatalf("expected mime error, got %v", err)
	}
	if _, err := env.svc.AddAttachment(9999, "memo.webm", "audio/webm", b64); !errors.Is(err, journal.ErrNotFound) {
		t.Fatalf("expected missing entry error, got %v", err)
	}
	oversized := strings.Repeat("A", (25*1024*1024/3+1)*4+64)
	if _, err := env.svc.AddAttachment(e.ID, "big.webm", "audio/webm", oversized); err == nil || !strings.Contains(err.Error(), "25 MB") {
		t.Fatalf("expected size error, got %v", err)
	}

	att, err := env.svc.AddAttachment(e.ID, "  my memo.webm  ", "audio/webm;codecs=opus", b64)
	if err != nil {
		t.Fatal(err)
	}
	if att.ID <= 0 || att.EntryID != e.ID || att.FileName != "my memo.webm" || att.Mime != "audio/webm" || att.SizeBytes != int64(len(audio)) || att.CreatedAt == "" || att.Pending {
		t.Fatalf("attachment = %+v", att)
	}
	dir := filepath.Join(env.data, "attachments", "journal")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".webm") {
		t.Fatalf("stored files = %v", files)
	}
	var owner, stored, sha string
	if err := env.st.DB().QueryRow(
		`SELECT owner_module, stored_name, sha256 FROM attachments WHERE id = ?`, att.ID,
	).Scan(&owner, &stored, &sha); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(audio)
	if owner != "journal" || stored != files[0].Name() || sha != hex.EncodeToString(sum[:]) {
		t.Fatalf("row owner=%q stored=%q sha=%q", owner, stored, sha)
	}

	// Data URL supplies the MIME type and filename extension.
	second, err := env.svc.AddAttachment(e.ID, "voice note", "", "data:audio/ogg;base64,"+base64.StdEncoding.EncodeToString([]byte("ogg-bytes")))
	if err != nil {
		t.Fatal(err)
	}
	if second.Mime != "audio/ogg" || second.FileName != "voice note.ogg" || second.SizeBytes != 9 {
		t.Fatalf("second attachment = %+v", second)
	}

	list, err := env.svc.ListAttachments(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != att.ID || list[1].ID != second.ID || list[0].Pending {
		t.Fatalf("list = %+v", list)
	}

	// Attachments hydrate in GetEntry, GetEntryByDate and ListEntries with one
	// query even across multiple entries.
	other := mustSaveEntry(t, env.svc, "2026-12-21", "Other day")
	got, err := env.svc.GetEntry(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attachments) != 2 {
		t.Fatalf("GetEntry attachments = %+v", got.Attachments)
	}
	byDate, err := env.svc.GetEntryByDate("2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(byDate.Attachments) != 2 {
		t.Fatalf("GetEntryByDate attachments = %+v", byDate.Attachments)
	}
	entries, err := env.svc.ListEntries(journal.EntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d", len(entries))
	}
	for _, entry := range entries {
		if entry.Attachments == nil {
			t.Fatalf("entry %d has nil attachments", entry.ID)
		}
		if entry.ID == e.ID && len(entry.Attachments) != 2 {
			t.Fatalf("list attachments = %+v", entry.Attachments)
		}
		if entry.ID == other.ID && len(entry.Attachments) != 0 {
			t.Fatalf("other attachments = %+v", entry.Attachments)
		}
	}

	data, err := env.svc.GetAttachmentData(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if data.ID != att.ID || data.EntryID != e.ID || data.FileName != att.FileName || data.Mime != "audio/webm" {
		t.Fatalf("attachment data = %+v", data)
	}
	decoded, err := base64.StdEncoding.DecodeString(data.Base64)
	if err != nil || string(decoded) != string(audio) {
		t.Fatalf("decoded data = %q, err=%v", decoded, err)
	}
	if _, err := env.svc.GetAttachmentData(99999); err == nil {
		t.Fatal("expected not found data error")
	}

	// Delete removes both the row and stored file.
	if err := env.svc.DeleteAttachment(att.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.GetAttachmentData(att.ID); err == nil {
		t.Fatal("deleted attachment should not be readable")
	}
	if err := env.svc.DeleteAttachment(att.ID); err == nil {
		t.Fatal("second delete should error")
	}
	if _, err := os.Stat(filepath.Join(dir, stored)); !os.IsNotExist(err) {
		t.Fatalf("stored file still exists or stat error: %v", err)
	}
}

func TestJournalAttachmentMissingFileAndFetchHook(t *testing.T) {
	env := newAttachEnv(t, true)
	e := mustSaveEntry(t, env.svc, "2026-12-22", "Synced memo")
	audio := []byte("cloud synced audio bytes")
	b64 := base64.StdEncoding.EncodeToString(audio)
	att, err := env.svc.AddAttachment(e.ID, "sync.webm", "audio/webm", b64)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := env.st.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, att.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(env.data, "attachments", "journal", stored)
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}

	list, err := env.svc.ListAttachments(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].Pending {
		t.Fatalf("expected pending placeholder, got %+v", list)
	}
	if _, err := env.svc.GetAttachmentData(att.ID); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected missing file error, got %v", err)
	}

	var fetched int64
	env.svc.SetAttachmentFetcher(func(id int64) error {
		fetched = id
		return os.WriteFile(full, audio, 0o600)
	})
	data, err := env.svc.GetAttachmentData(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetched != att.ID || data.Base64 != b64 {
		t.Fatalf("fetched=%d data=%+v", fetched, data)
	}
	list, err = env.svc.ListAttachments(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if list[0].Pending {
		t.Fatalf("expected no longer pending, got %+v", list[0])
	}

	// Error from the fetch hook propagates.
	_ = os.Remove(full)
	env.svc.SetAttachmentFetcher(func(id int64) error { return os.ErrNotExist })
	if _, err := env.svc.GetAttachmentData(att.ID); err == nil {
		t.Fatal("expected fetch error")
	}
}

func TestJournalLargeAttachmentFileIsRejectedAndListEntriesHydratesSubset(t *testing.T) {
	env := newAttachEnv(t, true)
	withMemo := mustSaveEntry(t, env.svc, "2026-12-20", "With memo")
	for i := 0; i < 5; i++ {
		mustSaveEntry(t, env.svc, fmt.Sprintf("2026-11-%02d", i+1), fmt.Sprintf("Old %d", i))
	}
	att, err := env.svc.AddAttachment(withMemo.ID, "memo.webm", "audio/webm", base64.StdEncoding.EncodeToString([]byte("audio")))
	if err != nil {
		t.Fatal(err)
	}
	// A page of recent entries only loads attachments for those entry ids; the
	// tagged/attached older entry still resolves correctly.
	recent, err := env.svc.ListEntries(journal.EntryFilter{From: "2026-12-01", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].ID != withMemo.ID || len(recent[0].Attachments) != 1 || recent[0].Attachments[0].ID != att.ID {
		t.Fatalf("recent entries = %+v", recent)
	}
	all, err := env.svc.ListEntries(journal.EntryFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.ID == withMemo.ID && len(e.Attachments) != 1 {
			t.Fatalf("with memo attachments = %+v", e.Attachments)
		}
		if e.ID != withMemo.ID && len(e.Attachments) != 0 {
			t.Fatalf("unexpected attachments on entry %d: %+v", e.ID, e.Attachments)
		}
	}
	// An oversized file on disk (tampered/external) is rejected before reading
	// unbounded memory.
	var stored string
	if err := env.st.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, att.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(env.data, "attachments", "journal", stored)
	if err := os.Truncate(full, int64(25*1024*1024)+1); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.GetAttachmentData(att.ID); err == nil || !strings.Contains(err.Error(), "25 MB") {
		t.Fatalf("expected oversized attachment error, got %v", err)
	}
}

func TestJournalDeleteEntryRemovesAttachmentsRowsAndFiles(t *testing.T) {
	env := newAttachEnv(t, true)
	e := mustSaveEntry(t, env.svc, "2026-12-23", "Delete me")
	keep := mustSaveEntry(t, env.svc, "2026-12-24", "Keep me")
	b64 := base64.StdEncoding.EncodeToString([]byte("audio-bytes"))
	a1, err := env.svc.AddAttachment(e.ID, "one.webm", "audio/webm", b64)
	if err != nil {
		t.Fatal(err)
	}
	a2, err := env.svc.AddAttachment(e.ID, "two.mp3", "audio/mpeg", b64)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := env.svc.AddAttachment(keep.ID, "keep.webm", "audio/webm", b64)
	if err != nil {
		t.Fatal(err)
	}

	var storedA1, storedA2, storedKeep string
	_ = env.st.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, a1.ID).Scan(&storedA1)
	_ = env.st.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, a2.ID).Scan(&storedA2)
	_ = env.st.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, kept.ID).Scan(&storedKeep)
	dir := filepath.Join(env.data, "attachments", "journal")

	if err := env.svc.DeleteEntry(e.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := env.st.DB().QueryRow(`SELECT COUNT(*) FROM attachments WHERE owner_module = 'journal' AND owner_id = ?`, e.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected attachment rows removed, got %d", count)
	}
	for _, name := range []string{storedA1, storedA2} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("file %s should be removed (err=%v)", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, storedKeep)); err != nil {
		t.Fatalf("other entry file should remain: %v", err)
	}
	keptEntry, err := env.svc.GetEntry(keep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(keptEntry.Attachments) != 1 || keptEntry.Attachments[0].ID != kept.ID {
		t.Fatalf("keep attachments = %+v", keptEntry.Attachments)
	}
}
