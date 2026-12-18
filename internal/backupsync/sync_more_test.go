package backupsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAttachmentsPlaceholderLazyFetchAndDedupe(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	ts := "2026-01-01T00:00:00Z"
	noteID := a.exec(`INSERT INTO notes(title, body_md, created_at, updated_at) VALUES('With file','Body',?,?)`, ts, ts)
	content := []byte("secret attachment contents \x00\x01\x02")
	sha := sha256Hex(content)
	writeAttachment := func(dev *testDevice, stored string, data []byte) int64 {
		dir := filepath.Join(dev.dir, "attachments", "notes")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, stored), data, 0o600); err != nil {
			t.Fatalf("write attachment: %v", err)
		}
		return dev.exec(`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
			VALUES('notes', ?, ?, ?, 'image/png', ?, ?, ?)`, noteID, stored+".png", stored, len(data), sha, ts)
	}
	att1 := writeAttachment(a, "storedA1.png", content)
	att2 := writeAttachment(a, "storedA2.png", content) // duplicate bytes, distinct row

	sumA := a.sync()
	if sumA.BlobsUploaded != 1 {
		t.Fatalf("expected 1 uploaded blob (dedupe), got %+v", sumA)
	}
	if remote.blobPuts != 1 {
		t.Fatalf("expected dedupe to avoid duplicate PutBlob, got %d", remote.blobPuts)
	}
	uploaded := remote.blobs[blobStorageID(DeriveSpaceID(testKey), sha)]
	if len(uploaded) == 0 {
		t.Fatal("encrypted blob missing on remote")
	}
	blobID := blobStorageID(DeriveSpaceID(testKey), sha)
	if strings.Contains(string(uploaded), "secret attachment contents") {
		t.Fatal("remote blob contains plaintext")
	}

	// Device B receives metadata placeholders only.
	b.sync()
	if n := b.count(`SELECT COUNT(*) FROM attachments`); n != 2 {
		t.Fatalf("expected 2 attachment metadata rows on B, got %d", n)
	}
	if n := b.count(`SELECT COUNT(*) FROM attachments WHERE stored_name <> ''`); n != 0 {
		t.Fatalf("expected empty stored_name placeholders on B, got %d with names", n)
	}
	if n := b.count(`SELECT COUNT(*) FROM sync_attachments WHERE status = 'pending'`); n != 2 {
		t.Fatalf("expected 2 pending attachments, got %d", n)
	}
	pending, err := b.svc.PendingAttachments()
	if err != nil {
		t.Fatalf("pending list: %v", err)
	}
	if len(pending) != 2 || pending[0].SHA256 != sha || pending[0].FileName == "" {
		t.Fatalf("unexpected pending list: %+v", pending)
	}
	st, _ := b.svc.Status()
	if st.PendingAttachments != 2 {
		t.Fatalf("status pending count: %d", st.PendingAttachments)
	}
	bAtt1 := b.scalarInt(`SELECT id FROM attachments WHERE file_name = 'storedA1.png.png'`)
	bAtt2 := b.scalarInt(`SELECT id FROM attachments WHERE file_name = 'storedA2.png.png'`)
	if bAtt1 == 0 || bAtt2 == 0 {
		t.Fatalf("could not locate synced attachments: %d %d", bAtt1, bAtt2)
	}

	// Lazy fetch on demand: missing remote blob returns a friendly error and
	// no partial file. EnsureAttachmentLocal respects an absent Sync Key.
	remote.dropBlobGet[blobID] = true
	if err := b.svc.EnsureAttachmentLocal(context.Background(), bAtt1); err == nil || !strings.Contains(err.Error(), "ready to sync") {
		t.Fatalf("expected ready-to-sync error, got %v", err)
	}
	remote.dropBlobGet[blobID] = false
	if err := b.svc.EnsureAttachmentLocal(context.Background(), bAtt1); err != nil {
		t.Fatalf("lazy fetch failed: %v", err)
	}
	stored1 := b.str(`SELECT stored_name FROM attachments WHERE id = ?`, bAtt1)
	if stored1 == "" {
		t.Fatal("stored_name not populated after fetch")
	}
	if filepath.Base(stored1) != stored1 || strings.ContainsAny(stored1, `/\`) {
		t.Fatalf("unsafe stored_name generated: %q", stored1)
	}
	gotPath := filepath.Join(b.dir, "attachments", "notes", stored1)
	got, err := os.ReadFile(gotPath)
	if err != nil || string(got) != string(content) {
		t.Fatalf("downloaded file mismatch: %q %v", got, err)
	}
	if n := b.count(`SELECT COUNT(*) FROM sync_attachments WHERE attachment_id = ? AND status = 'uploaded'`, bAtt1); n != 1 {
		t.Fatalf("attachment status not marked uploaded")
	}
	if n := b.count(`SELECT COUNT(*) FROM sync_attachments WHERE status = 'pending'`); n != 1 {
		t.Fatalf("expected 1 remaining pending attachment, got %d", n)
	}

	// Without a Sync Key the placeholder cannot be fetched.
	_ = b.svc.secrets.Delete(secretSyncKey)
	if err := b.svc.EnsureAttachmentLocal(context.Background(), bAtt2); err == nil || !strings.Contains(err.Error(), "ready to sync") {
		t.Fatalf("expected key-related ready-to-sync error, got %v", err)
	}
	_ = b.svc.secrets.Set(secretSyncKey, testKey)

	// Device C downloads the remaining blob via explicit fetch-all.
	c := newTestDevice(t, remote)
	c.now = base
	c.configure(remote)
	c.useKey(testKey)
	c.sync()
	cPending, err := c.svc.PendingAttachments()
	if err != nil || len(cPending) != 2 {
		t.Fatalf("C pending: %v %+v", err, cPending)
	}
	// Tampered ciphertext must be rejected and leave the placeholder intact.
	origBlob := append([]byte(nil), remote.blobs[blobID]...)
	tampered := append([]byte(nil), origBlob...)
	tampered[len(tampered)-1] ^= 0xAA
	remote.blobs[blobID] = tampered
	cAtt1 := c.scalarInt(`SELECT id FROM attachments WHERE file_name = 'storedA1.png.png'`)
	if err := c.svc.EnsureAttachmentLocal(context.Background(), cAtt1); err == nil {
		t.Fatal("tampered blob was accepted")
	}
	if got := c.str(`SELECT stored_name FROM attachments WHERE id = ?`, cAtt1); got != "" {
		t.Fatalf("tampered download wrote stored_name: %q", got)
	}
	remote.blobs[blobID] = origBlob
	sumC, err := c.svc.FetchPendingAttachments(context.Background())
	if err != nil {
		t.Fatalf("fetch all pending: %v", err)
	}
	if sumC.BlobsDownloaded != 2 || sumC.PendingAttachments != 0 {
		t.Fatalf("unexpected fetch summary: %+v", sumC)
	}
	if n := c.count(`SELECT COUNT(*) FROM sync_attachments WHERE status = 'pending'`); n != 0 {
		t.Fatalf("pending attachments left on C: %d", n)
	}
	_ = att1
	_ = att2
}

func TestAttachmentPathSafety(t *testing.T) {
	e := &engine{attachDir: filepath.Join("data", "attachments")}
	if got := e.attachmentPath("notes", "../../evil.txt"); strings.Contains(got, "..") {
		t.Fatalf("path traversal escaped: %q", got)
	}
	for _, bad := range []string{"", ".", "..", "/", `\`, "   "} {
		got := e.attachmentPath("notes", bad)
		if got != "" {
			t.Fatalf("unsafe stored_name %q accepted: %q", bad, got)
		}
	}
	if got := attachmentOwnerSubdir("business_money"); got != "business" {
		t.Fatalf("business_money subdir: %q", got)
	}
	if got := attachmentOwnerSubdir("../../x"); strings.ContainsAny(got, `./\`) {
		t.Fatalf("unsafe owner subdir: %q", got)
	}
}

func TestServiceLifecycleKeyChangeAndReset(t *testing.T) {
	remote1 := newFakeRemote()
	remote2 := newFakeRemote()
	remote2.provider = ProviderFirebase
	a := newTestDevice(t, remote1)
	base := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	a.now = base
	a.configure(remote1)

	gen, err := a.svc.GenerateSyncKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if !strings.HasPrefix(gen.Key, "PSK1-") || !gen.Status.SyncKeyConfigured || !gen.Status.Configured {
		t.Fatalf("unexpected generated key status: %+v", gen)
	}
	if gen.Status.SpaceID != DeriveSpaceID(gen.Key) {
		t.Fatalf("space id mismatch")
	}
	rawStatus, _ := json.Marshal(gen.Status)
	if strings.Contains(string(rawStatus), gen.Key) || strings.Contains(string(rawStatus), "anon-key-for-tests-123456") {
		t.Fatal("status leaked secret material")
	}
	if err := a.svc.TestConnection(context.Background()); err != nil {
		t.Fatalf("test connection: %v", err)
	}

	ts := "2026-01-01T00:00:00Z"
	a.exec(`INSERT INTO projects(name, created_at, updated_at) VALUES('P1',?,?)`, ts, ts)
	a.exec(`INSERT INTO settings(key, value) VALUES('empty_setting','')`)
	a.sync()
	firstObjects := len(remote1.objects)
	if firstObjects == 0 {
		t.Fatal("expected objects uploaded to first provider")
	}
	st, _ := a.svc.Status()
	if st.LastSyncAt == "" || st.LastError != "" || st.LastSummary.Pushed == 0 {
		t.Fatalf("unexpected status after sync: %+v", st)
	}

	// Re-saving the same key must not reset mappings.
	mapsBefore := a.count(`SELECT COUNT(*) FROM sync_local`)
	a.useKey(gen.Key)
	if got := a.count(`SELECT COUNT(*) FROM sync_local`); got != mapsBefore || mapsBefore == 0 {
		t.Fatalf("same key reset mappings: before=%d after=%d", mapsBefore, got)
	}

	// Switching provider target resets local sync metadata but keeps data/key.
	next, err := a.svc.SaveProvider(ProviderConfigInput{
		Provider:          ProviderFirebase,
		FirebaseProjectID: "demo-project",
		FirebaseAPIKey:    "firebase-api-key-123456",
	})
	if err != nil {
		t.Fatalf("save firebase provider: %v", err)
	}
	if next.Provider != ProviderFirebase || !next.ProviderConfigured || !next.SyncKeyConfigured {
		t.Fatalf("unexpected status after provider switch: %+v", next)
	}
	if got := a.count(`SELECT COUNT(*) FROM projects`); got != 1 {
		t.Fatalf("data lost on provider switch: %d", got)
	}
	if got := a.count(`SELECT COUNT(*) FROM sync_local`); got != 0 {
		t.Fatalf("sync mappings not reset on provider switch: %d", got)
	}
	if st, _ := a.svc.Status(); st.LastSyncAt != "" || st.LastSummary.Pushed != 0 {
		t.Fatalf("last sync state not cleared: %+v", st)
	}
	a.svc.SetRemoteFactory(func(cfg RemoteConfig) (Remote, error) {
		if cfg.Provider != ProviderFirebase || cfg.FirebaseProjectID != "demo-project" || cfg.FirebaseBucket != "demo-project.appspot.com" {
			t.Fatalf("unexpected resolved firebase config: %+v", cfg)
		}
		return remote2, nil
	})
	a.sync()
	if len(remote2.objects) == 0 {
		t.Fatal("data was not re-uploaded to the new provider target")
	}
	if len(remote1.objects) != firstObjects {
		t.Fatalf("old provider received more objects: %d -> %d", firstObjects, len(remote1.objects))
	}
	a.sync()
	if got := a.str(`SELECT value FROM settings WHERE key='empty_setting'`); got != "" {
		t.Fatalf("empty setting changed: %q", got)
	}

	// Changing key resets mappings and space id.
	oldSpace := next.SpaceID
	key2 := "PSK1-ZZZZZZZZ-ZZZZZZZZ-ZZZZZZZZ-ZZZZZZZZ"
	st2, err := a.svc.SetSyncKey(key2)
	if err != nil {
		t.Fatalf("set key2: %v", err)
	}
	if st2.SpaceID == oldSpace || st2.SpaceID != DeriveSpaceID(key2) {
		t.Fatalf("space id did not change: %q -> %q", oldSpace, st2.SpaceID)
	}
	if got := a.count(`SELECT COUNT(*) FROM sync_local`); got != 0 {
		t.Fatalf("mappings not reset on key change: %d", got)
	}

	// Scheduler only syncs when enabled, auto and configured.
	st3, _ := a.svc.SetEnabled(true)
	if !st3.Enabled {
		t.Fatal("enable failed")
	}
	st4, _ := a.svc.SetAutoSync(true)
	if !st4.AutoSync {
		t.Fatal("auto sync flag failed")
	}
	putsBeforeScheduled := remote2.putCount
	a.svc.runScheduled()
	if remote2.putCount <= putsBeforeScheduled {
		t.Fatal("scheduled sync did not run when enabled")
	}
	if _, err := a.svc.SetAutoSync(false); err != nil {
		t.Fatalf("disable auto: %v", err)
	}
	countBefore := remote2.putCount
	a.svc.runScheduled()
	if remote2.putCount != countBefore {
		t.Fatal("scheduler synced while auto sync disabled")
	}

	st5, err := a.svc.ClearSyncKey()
	if err != nil {
		t.Fatalf("clear key: %v", err)
	}
	if st5.SyncKeyConfigured || st5.Configured {
		t.Fatalf("key still reported configured: %+v", st5)
	}
	if got := a.count(`SELECT COUNT(*) FROM sync_local`); got != 0 {
		t.Fatalf("mappings not reset on clear: %d", got)
	}
}

func TestFreshDeviceSettingTombstoneAndResurrection(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	c := newTestDevice(t, remote)
	base := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	a.now = base.Add(1 * time.Second)
	b.now = base.Add(2 * time.Second)
	c.now = base.Add(3 * time.Second)
	for _, d := range []*testDevice{a, b, c} {
		d.configure(remote)
		d.useKey(testKey)
	}

	a.exec(`INSERT INTO settings(key, value) VALUES('note_theme','solarized')`)
	a.sync()
	b.sync()
	if got := b.str(`SELECT value FROM settings WHERE key='note_theme'`); got != "solarized" {
		t.Fatalf("setting not synced: %q", got)
	}
	// Delete on B. Fresh C never had the setting; it must remember the orphan
	// tombstone mapping and still not create the row.
	b.now = base.Add(10 * time.Second)
	b.exec(`DELETE FROM settings WHERE key='note_theme'`)
	b.sync()
	a.now = base.Add(11 * time.Second)
	a.sync()
	if n := a.count(`SELECT COUNT(*) FROM settings WHERE key='note_theme'`); n != 0 {
		t.Fatalf("setting not deleted on A")
	}
	c.now = base.Add(12 * time.Second)
	c.sync()
	if n := c.count(`SELECT COUNT(*) FROM settings WHERE key='note_theme'`); n != 0 {
		t.Fatalf("tombstoned setting appeared on fresh C")
	}
	if n := c.count(`SELECT COUNT(*) FROM sync_local WHERE table_name='settings' AND deleted=1`); n == 0 {
		t.Fatal("fresh device did not keep orphan setting tombstone")
	}
	// Recreate on C with a newer clock; A and B must resurrect it.
	c.now = base.Add(20 * time.Second)
	c.exec(`INSERT INTO settings(key, value) VALUES('note_theme','nord')`)
	c.sync()
	a.now = base.Add(21 * time.Second)
	a.sync()
	b.now = base.Add(22 * time.Second)
	b.sync()
	for name, d := range map[string]*testDevice{"A": a, "B": b} {
		if got := d.str(`SELECT value FROM settings WHERE key='note_theme'`); got != "nord" {
			t.Fatalf("setting not resurrected on %s: %q", name, got)
		}
	}
}

func TestStaleNaturalMappingRebindsToNewRow(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	a.configure(remote)
	a.useKey(testKey)
	a.exec(`INSERT INTO tags(name, color) VALUES('Alpha','#111')`)
	a.sync()
	oldUID := a.str(`SELECT uid FROM sync_local WHERE table_name='tags'`)
	// Simulate a local restore/reimport that removed the row without going
	// through sync (mapping remains active but points at a missing local row).
	a.exec(`DELETE FROM tags`)
	a.exec(`INSERT INTO tags(name, color) VALUES('Alpha','#222')`)
	a.sync()
	if got := a.str(`SELECT uid FROM sync_local WHERE table_name='tags'`); got != oldUID {
		t.Fatalf("natural key created a duplicate identity: %q -> %q", oldUID, got)
	}
	if n := a.count(`SELECT COUNT(*) FROM sync_local WHERE table_name='tags'`); n != 1 {
		t.Fatalf("unexpected tag mappings: %d", n)
	}
	if n := len(remote.objects); n != 1 {
		t.Fatalf("expected 1 remote tag object, got %d", n)
	}
}

// --- Supabase adapter tests ---

type supabaseTestServer struct {
	mu       sync.Mutex
	objects  map[string]fakeObject
	blobs    map[string]string
	requests int
	lastKey  string
	failMode string
}

func newSupabaseTestServer() *supabaseTestServer {
	return &supabaseTestServer{objects: map[string]fakeObject{}, blobs: map[string]string{}}
}

func (s *supabaseTestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if r.URL.Path == "/rest/v1/persona_sync_objects" {
		if s.failMode == "500" {
			http.Error(w, `{"error":"boom anon-key-1234567890"}`, http.StatusInternalServerError)
			return
		}
		if r.Header.Get("apikey") == "" || r.Header.Get("Authorization") != "Bearer "+r.Header.Get("apikey") {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		s.lastKey = r.Header.Get("apikey")
		switch r.Method {
		case http.MethodGet:
			if s.failMode == "badjson" {
				_, _ = io.WriteString(w, "{not json")
				return
			}
			if s.failMode == "badbase64" {
				_, _ = io.WriteString(w, `[{"key":"tags/uid12345","payload":"!!!","version":1}]`)
				return
			}
			out := []map[string]any{}
			for k, o := range s.objects {
				out = append(out, map[string]any{
					"key": k, "payload": base64.StdEncoding.EncodeToString(o.payload), "version": o.version,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		case http.MethodPost:
			var rows []struct {
				Key     string `json:"key"`
				Payload string `json:"payload"`
				Version int64  `json:"version"`
			}
			if err := json.NewDecoder(r.Body).Decode(&rows); err != nil {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			out := []map[string]any{}
			for _, row := range rows {
				if _, exists := s.objects[row.Key]; exists {
					http.Error(w, "duplicate key", http.StatusConflict)
					return
				}
				payload, _ := base64.StdEncoding.DecodeString(row.Payload)
				if row.Version == 0 {
					row.Version = 1
				}
				s.objects[row.Key] = fakeObject{payload: payload, version: row.Version}
				out = append(out, map[string]any{"key": row.Key, "version": row.Version})
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(out)
		case http.MethodPatch:
			eqKey := strings.TrimPrefix(r.URL.Query().Get("key"), "eq.")
			eqVersion := strings.TrimPrefix(r.URL.Query().Get("version"), "eq.")
			var body struct {
				Payload string `json:"payload"`
				Version int64  `json:"version"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			cur, ok := s.objects[eqKey]
			if !ok || fmt.Sprintf("%d", cur.version) != eqVersion {
				_ = json.NewEncoder(w).Encode([]map[string]any{})
				return
			}
			payload, _ := base64.StdEncoding.DecodeString(body.Payload)
			s.objects[eqKey] = fakeObject{payload: payload, version: body.Version}
			_ = json.NewEncoder(w).Encode([]map[string]any{{"key": eqKey, "version": body.Version}})
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
		return
	}
	if r.URL.Path == "/rest/v1/persona_sync_blobs" {
		if r.Header.Get("apikey") == "" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		sha := strings.TrimPrefix(r.URL.Query().Get("blob_id"), "eq.")
		switch r.Method {
		case http.MethodGet:
			rows := []map[string]any{}
			if payload, ok := s.blobs[sha]; ok {
				if strings.Contains(r.URL.RawQuery, "select=payload") {
					rows = append(rows, map[string]any{"payload": payload})
				} else {
					rows = append(rows, map[string]any{"blob_id": sha})
				}
			}
			_ = json.NewEncoder(w).Encode(rows)
		case http.MethodPost:
			var body struct {
				BlobID  string `json:"blob_id"`
				Payload string `json:"payload"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			if _, exists := s.blobs[body.BlobID]; exists {
				http.Error(w, "duplicate blob", http.StatusConflict)
				return
			}
			s.blobs[body.BlobID] = body.Payload
			w.WriteHeader(http.StatusCreated)
		}
		return
	}
	http.NotFound(w, r)
}

func TestSupabaseAdapterProtocol(t *testing.T) {
	fake := newSupabaseTestServer()
	srv := httptest.NewServer(fake)
	defer srv.Close()

	cfg := RemoteConfig{Provider: ProviderSupabase, SupabaseURL: srv.URL + "/rest/v1/", SupabaseAnonKey: "anon-key-1234567890"}
	remote, err := buildRemoteFromConfig(cfg, srv.Client())
	if err != nil {
		t.Fatalf("build supabase remote: %v", err)
	}
	if remote.Provider() != ProviderSupabase {
		t.Fatalf("provider: %q", remote.Provider())
	}
	ctx := context.Background()
	list, err := remote.ListObjects(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("empty list: %v %+v", err, list)
	}
	v1, err := remote.PutObject(ctx, "tags/uid12345", []byte("payload-1"), "")
	if err != nil || v1 != "1" {
		t.Fatalf("create: %q %v", v1, err)
	}
	if _, err := remote.PutObject(ctx, "tags/uid12345", []byte("dup"), ""); err != ErrConflict {
		t.Fatalf("expected conflict on duplicate create, got %v", err)
	}
	v2, err := remote.PutObject(ctx, "tags/uid12345", []byte("payload-2"), "1")
	if err != nil || v2 != "2" {
		t.Fatalf("update: %q %v", v2, err)
	}
	if _, err := remote.PutObject(ctx, "tags/uid12345", []byte("stale"), "1"); err != ErrConflict {
		t.Fatalf("expected conflict on stale update, got %v", err)
	}
	list, err = remote.ListObjects(ctx)
	if err != nil || len(list) != 1 || string(list[0].Payload) != "payload-2" || list[0].Version != "2" {
		t.Fatalf("list after writes: %v %+v", err, list)
	}
	if fake.lastKey != cfg.SupabaseAnonKey {
		t.Fatalf("apikey header not sent")
	}

	sha := strings.Repeat("a", 32) + "/" + strings.Repeat("b", 64)
	if has, err := remote.HasBlob(ctx, sha); err != nil || has {
		t.Fatalf("blob should not exist: %v %v", has, err)
	}
	if err := remote.PutBlob(ctx, sha, []byte("encrypted-blob")); err != nil {
		t.Fatalf("put blob: %v", err)
	}
	if err := remote.PutBlob(ctx, sha, []byte("encrypted-blob")); err != nil {
		t.Fatalf("idempotent put blob: %v", err)
	}
	if has, err := remote.HasBlob(ctx, sha); err != nil || !has {
		t.Fatalf("blob should exist: %v %v", has, err)
	}
	got, err := remote.GetBlob(ctx, sha)
	if err != nil || string(got) != "encrypted-blob" {
		t.Fatalf("get blob: %q %v", got, err)
	}
	if _, err := remote.GetBlob(ctx, strings.Repeat("a", 32)+"/"+strings.Repeat("c", 64)); err == nil {
		t.Fatal("missing blob returned no error")
	}
	if _, err := remote.HasBlob(ctx, "../bad"); err == nil {
		t.Fatal("invalid sha accepted")
	}

	for _, mode := range []string{"badjson", "badbase64", "500"} {
		fake.failMode = mode
		if _, err := remote.ListObjects(ctx); err == nil {
			t.Errorf("list with mode %s should fail", mode)
		}
	}
	fake.failMode = ""
}

// --- Firebase adapter tests ---

type firebaseTestServer struct {
	mu           sync.Mutex
	docs         map[string]string // docID -> base64 payload
	docTimes     map[string]string
	blobs        map[string][]byte
	identityHits int
	fail401Once  bool
	authKey      string
	versionTick  int
}

func newFirebaseTestServer() *firebaseTestServer {
	return &firebaseTestServer{
		docs:     map[string]string{},
		docTimes: map[string]string{},
		blobs:    map[string][]byte{},
	}
}

func (s *firebaseTestServer) nextTime() string {
	s.versionTick++
	return fmt.Sprintf("2026-01-01T00:00:%02d.000Z", s.versionTick)
}

func (s *firebaseTestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.URL.Path == "/identity/accounts:signUp":
		s.identityHits++
		s.authKey = r.URL.Query().Get("key")
		if s.authKey == "bad-api-key" {
			http.Error(w, `{"error":{"message":"API key not valid"}}`, http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"idToken": fmt.Sprintf("tok-%d", s.identityHits), "expiresIn": "3600"})
		return
	case r.URL.Path == "/firestore/persona_sync_objects":
		if s.fail401Once {
			s.fail401Once = false
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		docs := []map[string]any{}
		for id, payload := range s.docs {
			docs = append(docs, map[string]any{
				"name":       "projects/demo-project/databases/(default)/documents/persona_sync_objects/" + id,
				"updateTime": s.docTimes[id],
				"fields": map[string]any{
					"payload": map[string]any{"stringValue": payload},
				},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"documents": docs})
		return
	case strings.HasPrefix(r.URL.Path, "/firestore/persona_sync_objects/"):
		if s.fail401Once {
			s.fail401Once = false
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/firestore/persona_sync_objects/")
		var body struct {
			Fields map[string]struct {
				StringValue string `json:"stringValue"`
			} `json:"fields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		_, exists := s.docs[id]
		if r.URL.Query().Get("currentDocument.exists") == "false" {
			if exists {
				http.Error(w, `{"error":{"status":"ALREADY_EXISTS"}}`, http.StatusConflict)
				return
			}
		} else {
			want := r.URL.Query().Get("currentDocument.updateTime")
			if !exists || s.docTimes[id] != want {
				http.Error(w, `{"error":{"status":"FAILED_PRECONDITION","message":"update_time mismatch"}}`, http.StatusBadRequest)
				return
			}
		}
		s.docs[id] = body.Fields["payload"].StringValue
		s.docTimes[id] = s.nextTime()
		_ = json.NewEncoder(w).Encode(map[string]any{"updateTime": s.docTimes[id]})
		return
	case r.URL.Path == "/storage":
		name := r.URL.Query().Get("name")
		sha := strings.TrimPrefix(name, "persona_sync/blobs/")
		switch r.Method {
		case http.MethodPost:
			data, _ := io.ReadAll(r.Body)
			s.blobs[sha] = data
			_ = json.NewEncoder(w).Encode(map[string]any{"name": name})
		case http.MethodGet:
			data, ok := s.blobs[sha]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if r.URL.Query().Get("alt") == "media" {
				_, _ = w.Write(data)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": name})
		}
		return
	}
	http.NotFound(w, r)
}

func TestFirebaseAdapterProtocol(t *testing.T) {
	fake := newFirebaseTestServer()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := RemoteConfig{
		Provider:          ProviderFirebase,
		FirebaseProjectID: "demo-project",
		FirebaseBucket:    "demo-project.appspot.com",
		FirebaseAPIKey:    "firebase-api-key-123456",
	}
	endpoints := FirebaseEndpoints{
		Identity:  srv.URL + "/identity",
		Firestore: srv.URL + "/firestore",
		Storage:   srv.URL + "/storage",
	}
	remote, err := newFirebaseRemote(cfg, srv.Client(), endpoints)
	if err != nil {
		t.Fatalf("new firebase remote: %v", err)
	}
	ctx := context.Background()
	if list, err := remote.ListObjects(ctx); err != nil || len(list) != 0 {
		t.Fatalf("empty list: %v %+v", err, list)
	}
	if fake.identityHits != 1 || fake.authKey != cfg.FirebaseAPIKey {
		t.Fatalf("anonymous auth not called correctly: %d %q", fake.identityHits, fake.authKey)
	}
	key := "notes/uid12345"
	v1, err := remote.PutObject(ctx, key, []byte("payload-1"), "")
	if err != nil || v1 == "" {
		t.Fatalf("create: %q %v", v1, err)
	}
	if _, err := remote.PutObject(ctx, key, []byte("dup"), ""); err != ErrConflict {
		t.Fatalf("expected create conflict, got %v", err)
	}
	v2, err := remote.PutObject(ctx, key, []byte("payload-2"), v1)
	if err != nil || v2 == "" || v2 == v1 {
		t.Fatalf("update: %q %v", v2, err)
	}
	if _, err := remote.PutObject(ctx, key, []byte("stale"), v1); err != ErrConflict {
		t.Fatalf("expected stale update conflict, got %v", err)
	}
	list, err := remote.ListObjects(ctx)
	if err != nil || len(list) != 1 || list[0].Key != key || string(list[0].Payload) != "payload-2" || list[0].Version != v2 {
		t.Fatalf("list after writes: %v %+v", err, list)
	}

	// A 401 triggers token refresh and a transparent retry.
	fake.fail401Once = true
	if _, err := remote.ListObjects(ctx); err != nil {
		t.Fatalf("401 retry failed: %v", err)
	}
	if fake.identityHits != 2 {
		t.Fatalf("expected re-auth after 401, identity hits=%d", fake.identityHits)
	}

	sha := strings.Repeat("c", 32) + "/" + strings.Repeat("d", 64)
	if has, err := remote.HasBlob(ctx, sha); err != nil || has {
		t.Fatalf("blob should not exist: %v %v", has, err)
	}
	if err := remote.PutBlob(ctx, sha, []byte("encrypted")); err != nil {
		t.Fatalf("put blob: %v", err)
	}
	if has, err := remote.HasBlob(ctx, sha); err != nil || !has {
		t.Fatalf("blob should exist: %v %v", has, err)
	}
	if got, err := remote.GetBlob(ctx, sha); err != nil || string(got) != "encrypted" {
		t.Fatalf("get blob: %q %v", got, err)
	}
	if _, err := remote.GetBlob(ctx, strings.Repeat("c", 32)+"/"+strings.Repeat("e", 64)); err == nil {
		t.Fatal("missing blob returned no error")
	}

	// Anonymous auth disabled gives a helpful error.
	bad := cfg
	bad.FirebaseAPIKey = "bad-api-key"
	badRemote, _ := newFirebaseRemote(bad, srv.Client(), endpoints)
	if _, err := badRemote.ListObjects(ctx); err == nil || !strings.Contains(err.Error(), "Anonymous authentication") {
		t.Fatalf("expected helpful auth error, got %v", err)
	}
}

func TestProviderErrorRedactionAndSyncFailure(t *testing.T) {
	fake := newSupabaseTestServer()
	fake.failMode = "500"
	srv := httptest.NewServer(fake)
	defer srv.Close()
	dev := newTestDevice(t, nil)
	dev.svc.SetHTTPClient(srv.Client())
	secret := "anon-key-1234567890"
	if _, err := dev.svc.SaveProvider(ProviderConfigInput{
		Provider: ProviderSupabase, SupabaseURL: srv.URL, SupabaseAnonKey: secret,
	}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	// Inject a fixed key so SyncNow does not depend on key generation.
	_ = dev.svc.secrets.Set(secretSyncKey, testKey)
	err := dev.svc.TestConnection(context.Background())
	if err == nil {
		t.Fatal("expected connection failure")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("connection error leaked provider key: %v", err)
	}
	if _, err := dev.svc.SyncNow(context.Background()); err == nil {
		t.Fatal("expected sync failure")
	}
	st, _ := dev.svc.Status()
	if st.LastError == "" || strings.Contains(st.LastError, secret) || strings.Contains(st.LastError, testKey) {
		t.Fatalf("stored last_error leaked secret or empty: %q", st.LastError)
	}
	// Error bodies are length-limited and control characters stripped.
	long := strings.Repeat("A\n\t", 1000)
	clean := sanitizeBody([]byte(long))
	if len(clean) > 400 || strings.ContainsAny(clean, "\n\t") {
		t.Fatalf("sanitizeBody failed: len=%d", len(clean))
	}
}

func TestTamperedRemoteObjectAndInvalidKeySkip(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	a.configure(remote)
	a.useKey(testKey)
	a.exec(`INSERT INTO tags(name, color) VALUES('X','#000')`)
	a.sync()
	for key, obj := range remote.objects {
		// Flip the last byte of the ciphertext to simulate tampering.
		bad := append([]byte(nil), obj.payload...)
		bad[len(bad)-1] ^= 0xFF
		remote.objects[key] = fakeObject{payload: bad, version: obj.version}
	}
	if err := a.syncErr(); err == nil || !strings.Contains(err.Error(), "decrypt") {
		t.Fatalf("expected decrypt failure for tampered object, got %v", err)
	}
	// Unknown tables, malformed ids and objects from other sync spaces (for
	// example an old Sync Key) are safely ignored.
	space := DeriveSpaceID(testKey)
	remote.objects = map[string]fakeObject{
		space + "/bogus/uid12345":                        {payload: []byte("junk"), version: 1},
		space + "/tags/abc":                              {payload: []byte("junk"), version: 1},
		"ffffffffffffffffffffffffffffffff/tags/uid12345": {payload: []byte("junk"), version: 1},
	}
	if _, err := a.svc.SyncNow(context.Background()); err != nil {
		t.Fatalf("foreign/unknown keys should be skipped without failing sync: %v", err)
	}
	// A correctly encrypted object that claims a non-syncable setting must fail
	// validation before it can touch local settings.
	key := spaceObjectKey(space, "settings", deterministicSettingUID("sync_provider"))
	plain, _ := json.Marshal(payloadDoc{
		V: payloadFormatVersion, Table: "settings", UID: deterministicSettingUID("sync_provider"),
		Clock: 1, Data: map[string]any{"key": "sync_provider", "value": "firebase"},
	})
	enc, err := encryptObject(DeriveEncryptionKey(testKey, DeriveSpaceID(testKey)), DeriveSpaceID(testKey), key, plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	remote.objects = map[string]fakeObject{key: {payload: enc, version: 1}}
	if err := a.syncErr(); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected non-syncable setting rejection, got %v", err)
	}
	if got := a.str(`SELECT value FROM settings WHERE key='sync_provider'`); got != ProviderSupabase {
		t.Fatalf("remote tampering overwrote local sync_provider: %q", got)
	}
}
