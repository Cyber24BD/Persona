package backupsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"persona/internal/ai"
	"persona/internal/analysis"
	"persona/internal/mcp"
	"persona/internal/modules"
	"persona/internal/modules/business"
	"persona/internal/modules/focus"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/notes"
	"persona/internal/modules/planner"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/skills"
	"persona/internal/modules/todos"
	"persona/internal/modules/whiteboards"
	"persona/internal/secrets"
	"persona/internal/store"
)

type memSecrets struct {
	mu   sync.Mutex
	data map[string]string
}

func newMemSecrets() *memSecrets { return &memSecrets{data: map[string]string{}} }

func (m *memSecrets) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data[key], nil
}
func (m *memSecrets) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}
func (m *memSecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

// fakeRemote implements the provider protocol in memory with CAS semantics.
type fakeRemote struct {
	mu       sync.Mutex
	provider string
	objects  map[string]fakeObject
	blobs    map[string][]byte
	putCount int
	blobPuts int
	failList error
	failPut  error
	failBlob error
	// conflictOnce forces the next PutObject to fail with ErrConflict.
	conflictOnce bool
	// dropBlobGet makes GetBlob return not found for a sha.
	dropBlobGet map[string]bool
}

type fakeObject struct {
	payload []byte
	version int64
}

func newFakeRemote() *fakeRemote {
	return &fakeRemote{
		provider:    ProviderSupabase,
		objects:     map[string]fakeObject{},
		blobs:       map[string][]byte{},
		dropBlobGet: map[string]bool{},
	}
}

func (f *fakeRemote) Provider() string { return f.provider }

func (f *fakeRemote) ListObjects(ctx context.Context) ([]RemoteObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failList != nil {
		return nil, f.failList
	}
	keys := make([]string, 0, len(f.objects))
	for k := range f.objects {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]RemoteObject, 0, len(keys))
	for _, k := range keys {
		o := f.objects[k]
		out = append(out, RemoteObject{
			Key:     k,
			Version: fmt.Sprintf("%d", o.version),
			Payload: append([]byte(nil), o.payload...),
		})
	}
	return out, nil
}

func (f *fakeRemote) PutObject(ctx context.Context, key string, payload []byte, ifVersion string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failPut != nil {
		return "", f.failPut
	}
	if f.conflictOnce {
		f.conflictOnce = false
		return "", ErrConflict
	}
	cur, exists := f.objects[key]
	if ifVersion == "" && exists {
		return "", ErrConflict
	}
	if ifVersion != "" {
		if !exists || fmt.Sprintf("%d", cur.version) != ifVersion {
			return "", ErrConflict
		}
	}
	cur.payload = append([]byte(nil), payload...)
	cur.version++
	f.objects[key] = cur
	f.putCount++
	return fmt.Sprintf("%d", cur.version), nil
}

func (f *fakeRemote) HasBlob(ctx context.Context, sha string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failBlob != nil {
		return false, f.failBlob
	}
	_, ok := f.blobs[sha]
	return ok, nil
}

func (f *fakeRemote) PutBlob(ctx context.Context, sha string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failBlob != nil {
		return f.failBlob
	}
	if _, ok := f.blobs[sha]; !ok {
		f.blobPuts++
	}
	f.blobs[sha] = append([]byte(nil), data...)
	return nil
}

func (f *fakeRemote) GetBlob(ctx context.Context, sha string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failBlob != nil {
		return nil, f.failBlob
	}
	if f.dropBlobGet[sha] {
		return nil, errors.New("blob not found")
	}
	b, ok := f.blobs[sha]
	if !ok {
		return nil, errors.New("blob not found")
	}
	return append([]byte(nil), b...), nil
}

type testDevice struct {
	t   *testing.T
	dir string
	st  *store.Store
	svc *Service
	sec *memSecrets
	now time.Time
}

func newTestDevice(t *testing.T, remote Remote) *testDevice {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "persona.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatalf("migrate core: %v", err)
	}
	secStore := secrets.New(filepath.Join(dir, "secrets.fallback"))
	aiSvc := ai.NewService(st, secStore)
	reg := modules.NewRegistry(
		projects.NewModule(projects.NewService(st)),
		todos.NewModule(todos.NewService(st)),
		habits.NewModule(habits.NewService(st)),
		journal.NewModule(journal.NewService(st)),
		notes.NewModule(notes.NewService(st, dir)),
		skills.NewModule(skills.NewService(st, dir)),
		schedule.NewModule(schedule.NewService(st)),
		business.NewModule(business.NewService(st, dir)),
		whiteboards.NewModule(whiteboards.NewService(st)),
		planner.NewModule(planner.NewService(st)),
		focus.NewModule(focus.NewService(st)),
		ai.NewModule(aiSvc),
		mcp.NewModule(mcp.NewService(st, secStore, aiSvc, "test")),
		analysis.NewModule(analysis.NewService(st, aiSvc, filepath.Join(dir, "exports"))),
		NewModule(NewService(st, secStore, dir)),
	)
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	svc := NewService(st, nil, dir)
	mem := newMemSecrets()
	svc.secrets = mem
	dev := &testDevice{t: t, dir: dir, st: st, svc: svc, sec: mem, now: time.Now().UTC()}
	if remote != nil {
		svc.SetRemoteFactory(func(RemoteConfig) (Remote, error) { return remote, nil })
	}
	return dev
}

func (d *testDevice) configure(remote Remote) {
	d.t.Helper()
	if remote != nil {
		d.svc.SetRemoteFactory(func(RemoteConfig) (Remote, error) { return remote, nil })
	}
	d.svc.now = func() time.Time { return d.now }
	if _, err := d.svc.SaveProvider(ProviderConfigInput{
		Provider:        ProviderSupabase,
		SupabaseURL:     "https://example.supabase.co",
		SupabaseAnonKey: "anon-key-for-tests-123456",
	}); err != nil {
		d.t.Fatalf("save provider: %v", err)
	}
}

func (d *testDevice) useKey(key string) {
	d.t.Helper()
	if _, err := d.svc.SetSyncKey(key); err != nil {
		d.t.Fatalf("set key: %v", err)
	}
}

func (d *testDevice) sync() Summary {
	d.t.Helper()
	sum, err := d.svc.SyncNow(context.Background())
	if err != nil {
		st, _ := d.svc.Status()
		d.t.Fatalf("sync failed: %v (last error: %s)", err, st.LastError)
	}
	return sum
}

func (d *testDevice) syncErr() error {
	_, err := d.svc.SyncNow(context.Background())
	return err
}

func (d *testDevice) exec(q string, args ...any) int64 {
	d.t.Helper()
	res, err := d.st.DB().Exec(q, args...)
	if err != nil {
		d.t.Fatalf("exec %q: %v", q, err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (d *testDevice) count(q string, args ...any) int {
	d.t.Helper()
	var n int
	if err := d.st.DB().QueryRow(q, args...).Scan(&n); err != nil {
		d.t.Fatalf("count %q: %v", q, err)
	}
	return n
}

func (d *testDevice) str(q string, args ...any) string {
	d.t.Helper()
	var v string
	if err := d.st.DB().QueryRow(q, args...).Scan(&v); err != nil {
		d.t.Fatalf("str %q: %v", q, err)
	}
	return v
}

func (d *testDevice) scalarInt(q string, args ...any) int64 {
	d.t.Helper()
	var v int64
	if err := d.st.DB().QueryRow(q, args...).Scan(&v); err != nil {
		d.t.Fatalf("int %q: %v", q, err)
	}
	return v
}

const testKey = "PSK1-TESTKEY-ABCDEFGH-IJKLMNOP-QRSTUVWX"

func TestSyncKeyAndCrypto(t *testing.T) {
	k1, err := GenerateSyncKey()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.HasPrefix(k1, "PSK1-") {
		t.Fatalf("unexpected key format %q", k1)
	}
	if k2, _ := GenerateSyncKey(); k1 == k2 {
		t.Fatal("generated duplicate keys")
	}
	if _, err := NormalizeSyncKey(""); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := NormalizeSyncKey("short"); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := NormalizeSyncKey("has space in the key value"); err == nil {
		t.Fatal("key with spaces accepted")
	}
	norm, err := NormalizeSyncKey("  " + testKey + "  ")
	if err != nil || norm != testKey {
		t.Fatalf("normalize failed: %q %v", norm, err)
	}

	spaceA := DeriveSpaceID(testKey)
	spaceB := DeriveSpaceID("another-sync-key-value-123")
	if spaceA == spaceB || len(spaceA) != 32 {
		t.Fatalf("bad space ids: %q %q", spaceA, spaceB)
	}
	aesA := DeriveEncryptionKey(testKey, spaceA)
	aesB := DeriveEncryptionKey("another-sync-key-value-123", spaceB)
	plain := []byte(`{"hello":"world"}`)
	enc, err := encryptObject(aesA, spaceA, "notes/abc", plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if strings.Contains(string(enc), "hello") {
		t.Fatal("ciphertext contains plaintext")
	}
	got, err := decryptObject(aesA, spaceA, "notes/abc", enc)
	if err != nil || string(got) != string(plain) {
		t.Fatalf("decrypt failed: %q %v", got, err)
	}
	if _, err := decryptObject(aesA, spaceA, "notes/other", enc); err == nil {
		t.Fatal("AAD key mismatch accepted")
	}
	if _, err := decryptObject(aesB, spaceB, "notes/abc", enc); err == nil {
		t.Fatal("wrong key accepted")
	}
	tampered := append([]byte(nil), enc...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := decryptObject(aesA, spaceA, "notes/abc", tampered); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := decryptObject(aesA, spaceA, "notes/abc", enc[:5]); err == nil {
		t.Fatal("truncated ciphertext accepted")
	}

	blob, err := encryptBlob(aesA, spaceA, strings.Repeat("a", 64), []byte("file-bytes"))
	if err != nil {
		t.Fatalf("encrypt blob: %v", err)
	}
	if got, err := decryptBlob(aesA, spaceA, strings.Repeat("a", 64), blob); err != nil || string(got) != "file-bytes" {
		t.Fatalf("blob roundtrip failed: %q %v", got, err)
	}
}

func TestPayloadAndURLValidation(t *testing.T) {
	bad := [][]byte{
		[]byte(`not json`),
		[]byte(`{"v":2,"table":"tags","uid":"12345678"}`),
		[]byte(`{"v":1,"table":"tags","uid":"12345678","clock":1,"deleted":true,"data":{"name":"x"}}`),
		[]byte(`{"v":1,"table":"tags","uid":"12345678","clock":1,"data":{"name":{"nested":true}}}`),
		[]byte(`{"v":1,"table":"tags","uid":"12345678","clock":-1}`),
	}
	for i, raw := range bad {
		if _, err := decodePayload(raw); err == nil {
			t.Errorf("bad payload %d accepted", i)
		}
	}
	raw, err := encodePayload(payloadDoc{V: 1, Table: "settings", UID: deterministicSettingUID("ui_theme"), Data: map[string]any{"key": "ui_theme", "value": "dark"}})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	p, err := decodePayload(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := validatePayloadKey(p, "settings", deterministicSettingUID("ui_theme")); err != nil {
		t.Fatalf("valid setting rejected: %v", err)
	}
	pbad := p
	pbad.Data = map[string]any{"key": "sync_provider", "value": "firebase"}
	if err := validatePayloadKey(pbad, "settings", deterministicSettingUID("sync_provider")); err == nil {
		t.Fatal("sync setting allowed to sync")
	}
	pbad2 := p
	pbad2.UID = "differentuid1234"
	if err := validatePayloadKey(pbad2, "settings", deterministicSettingUID("ui_theme")); err == nil {
		t.Fatal("mismatched setting uid accepted")
	}

	if _, err := NormalizeSupabaseURL("http://example.com"); err == nil {
		t.Fatal("non-loopback http URL accepted")
	}
	if _, err := NormalizeSupabaseURL("https://user:pass@example.supabase.co"); err == nil {
		t.Fatal("URL credentials accepted")
	}
	if _, err := NormalizeSupabaseURL("https://example.supabase.co/?x=1"); err == nil {
		t.Fatal("URL query accepted")
	}
	u, err := NormalizeSupabaseURL("https://demo.supabase.co/rest/v1/")
	if err != nil || u != "https://demo.supabase.co" {
		t.Fatalf("URL normalization: %q %v", u, err)
	}
	if _, err := NormalizeSupabaseURL("http://127.0.0.1:9999"); err != nil {
		t.Fatalf("loopback http rejected: %v", err)
	}
	if err := ValidateFirebaseProjectID("demo-project"); err != nil {
		t.Fatalf("project id rejected: %v", err)
	}
	if err := ValidateFirebaseProjectID("BAD PROJ"); err == nil {
		t.Fatal("bad project id accepted")
	}
	if b, err := NormalizeFirebaseBucket("", "demo-project"); err != nil || b != "demo-project.appspot.com" {
		t.Fatalf("bucket default: %q %v", b, err)
	}
	if err := ValidateSupabaseKey("short"); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestSettingsSecretsAndLocalOnlyColumns(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	ts := "2026-01-01T00:00:00Z"
	a.exec(`INSERT INTO settings(key, value) VALUES('ui_theme','dark'),('backup_folder','C:\\secret'),('ai_api_key','super-secret'),('mcp_port','12345'),('onboarding_done','1')`)
	a.exec(`INSERT INTO ai_providers(name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at) VALUES('OpenAI','https://api.openai.com','keychain:A','gpt',1,0,?,?)`, ts, ts)
	a.exec(`INSERT INTO ai_models(provider_id, model_id, display_name, fetched_at) VALUES(1,'gpt-4o','GPT-4o',?)`, ts)
	a.exec(`INSERT INTO mcp_servers(name, transport, env_json, headers_json, created_at, updated_at) VALUES('srv','http','{"TOKEN":"envsecret"}','{"X-Key":"headersecret"}',?,?)`, ts, ts)
	a.exec(`INSERT INTO mcp_server_tools(server_id, tool_name, discovered_at) VALUES(1,'tool_a',?)`, ts)
	a.sync()

	b.sync()
	if got := b.str(`SELECT value FROM settings WHERE key='ui_theme'`); got != "dark" {
		t.Fatalf("synced setting missing: %q", got)
	}
	if got := b.str(`SELECT value FROM settings WHERE key='onboarding_done'`); got != "1" {
		t.Fatalf("synced setting missing: %q", got)
	}
	for _, key := range []string{"backup_folder", "ai_api_key", "mcp_port"} {
		if n := b.count(`SELECT COUNT(*) FROM settings WHERE key = ?`, key); n != 0 {
			t.Errorf("non-syncable setting %q leaked to device B", key)
		}
	}
	if got := b.str(`SELECT value FROM settings WHERE key='sync_provider'`); got != "supabase" {
		t.Fatalf("device B provider setting was overwritten: %q", got)
	}
	testSpace := DeriveSpaceID(testKey)
	if _, ok := remote.objects[spaceObjectKey(testSpace, "settings", deterministicSettingUID("backup_folder"))]; ok {
		t.Fatal("backup_folder was uploaded to sync provider")
	}
	if _, ok := remote.objects[spaceObjectKey(testSpace, "settings", deterministicSettingUID("sync_provider"))]; ok {
		t.Fatal("sync_provider was uploaded to sync provider")
	}
	if _, ok := remote.objects[spaceObjectKey(testSpace, "settings", deterministicSettingUID("ui_theme"))]; !ok {
		t.Fatal("ui_theme was not uploaded")
	}
	if n := b.count(`SELECT COUNT(*) FROM ai_providers`); n != 1 {
		t.Fatalf("ai provider not synced: %d", n)
	}
	if got := b.str(`SELECT key_ref FROM ai_providers WHERE id = 1`); got != "" {
		t.Fatalf("local secret key_ref leaked: %q", got)
	}
	if n := b.count(`SELECT COUNT(*) FROM ai_models`); n != 1 {
		t.Fatalf("ai model not synced")
	}
	if got := b.str(`SELECT provider_id FROM ai_models WHERE id = 1`); got == "" {
		t.Fatalf("ai model ref not synced")
	}
	if got := b.str(`SELECT env_json FROM mcp_servers WHERE id = 1`); got != "{}" {
		t.Fatalf("mcp env leaked: %q", got)
	}
	if got := b.str(`SELECT headers_json FROM mcp_servers WHERE id = 1`); got != "{}" {
		t.Fatalf("mcp headers leaked: %q", got)
	}
	if n := b.count(`SELECT COUNT(*) FROM mcp_server_tools`); n != 1 {
		t.Fatalf("mcp tool not synced")
	}
	// Local-only column values on B must be preserved when A updates the row.
	b.exec(`UPDATE ai_providers SET key_ref='keychain:B' WHERE id = 1`)
	b.exec(`UPDATE mcp_servers SET env_json='{"LOCAL":"keep"}', headers_json='{"Local":"keep"}' WHERE id = 1`)
	a.exec(`UPDATE ai_providers SET name='OpenAI Updated' WHERE id = 1`)
	a.exec(`UPDATE mcp_servers SET url='https://mcp.example' WHERE id = 1`)
	a.sync()
	b.sync()
	if got := b.str(`SELECT name FROM ai_providers WHERE id = 1`); got != "OpenAI Updated" {
		t.Fatalf("provider update not synced: %q", got)
	}
	if got := b.str(`SELECT key_ref FROM ai_providers WHERE id = 1`); got != "keychain:B" {
		t.Fatalf("local key_ref overwritten: %q", got)
	}
	if got := b.str(`SELECT env_json FROM mcp_servers WHERE id = 1`); got != `{"LOCAL":"keep"}` {
		t.Fatalf("local env_json overwritten: %q", got)
	}
	if got := b.str(`SELECT url FROM mcp_servers WHERE id = 1`); got != "https://mcp.example" {
		t.Fatalf("mcp update not synced: %q", got)
	}
	// Status payload must never contain secrets.
	status, err := a.svc.Status()
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	raw, _ := json.Marshal(status)
	for _, secret := range []string{testKey, "anon-key-for-tests-123456"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("status leaked secret %q", secret)
		}
	}
}

func TestMultiDeviceConvergenceConflictsAndTombstones(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	ts := "2026-01-01T00:00:00Z"
	projectID := a.exec(`INSERT INTO projects(name, description_md, client_id, created_at, updated_at) VALUES('Launch','Project body',0,?,?)`, ts, ts)
	boardID := a.exec(`INSERT INTO boards(project_id, name, position) VALUES(?,'Board',0)`, projectID)
	colID := a.exec(`INSERT INTO board_columns(board_id, name, position) VALUES(?,'Todo',0)`, boardID)
	a.exec(`INSERT INTO project_collaborators(project_id, name, role, created_at, updated_at) VALUES(?,'Sam','Dev',?,?)`, projectID, ts, ts)
	a.exec(`INSERT INTO project_updates(project_id, title, body_md, created_at, updated_at) VALUES(?,'Kickoff','Update body',?,?)`, projectID, ts, ts)
	taskID := a.exec(`INSERT INTO tasks(project_id, board_id, column_id, title, description_md, reminder_fired_at, created_at, updated_at) VALUES(?,?,?,'Write docs','Task body','2026-01-01T01:00:00Z',?,?)`, projectID, boardID, colID, ts, ts)
	a.exec(`INSERT INTO task_checklist_items(task_id, title, position) VALUES(?,'Draft',0)`, taskID)
	a.exec(`INSERT INTO task_comments(task_id, body, created_at) VALUES(?,'Looks good',?)`, taskID, ts)

	habitID := a.exec(`INSERT INTO habits(name, reminder_fired_date, created_at, updated_at) VALUES('Run','2026-01-01',?,?)`, ts, ts)
	a.exec(`INSERT INTO habit_logs(habit_id, date, value, note, created_at, updated_at) VALUES(?,'2026-01-02',1,'5k',?,?)`, habitID, ts, ts)

	notebookID := a.exec(`INSERT INTO notebooks(name, created_at, updated_at) VALUES('Shared',?,?)`, ts, ts)
	noteID := a.exec(`INSERT INTO notes(title, body_md, notebook_id, created_at, updated_at) VALUES('Note One','Hello',?,?,?)`, notebookID, ts, ts)
	a.exec(`INSERT INTO note_links(from_note_id, kind, to_module, to_id, to_title, created_at) VALUES(?,'entity','projects',?,'Launch',?)`, noteID, projectID, ts)
	a.exec(`INSERT INTO brainstorm_cards(note_id, text, x, y, created_at, updated_at) VALUES(?,'Idea',10,20,?,?)`, noteID, ts, ts)

	skillID := a.exec(`INSERT INTO skills(name, created_at, updated_at) VALUES('Go',?,?)`, ts, ts)
	a.exec(`INSERT INTO skill_logs(skill_id, date, minutes, note, created_at) VALUES(?,'2026-01-02',30,'practiced',?)`, skillID, ts)
	a.exec(`INSERT INTO skill_goals(skill_id, title, created_at, updated_at) VALUES(?,'Build app',?,?)`, skillID, ts, ts)
	a.exec(`INSERT INTO skill_resources(skill_id, title, url, created_at, updated_at) VALUES(?,'Docs','https://go.dev',?,?)`, skillID, ts, ts)
	a.exec(`INSERT INTO skill_certificates(skill_id, title, attachment_id, created_at, updated_at) VALUES(?,'Cert',0,?,?)`, skillID, ts, ts)

	eventID := a.exec(`INSERT INTO events(book_id, uid, title, start_at, end_at, created_at, updated_at) VALUES(1,'evt-1','Meeting','2026-01-03T10:00:00Z','2026-01-03T11:00:00Z',?,?)`, ts, ts)
	a.exec(`INSERT INTO event_links(event_id, module, entity_id) VALUES(?, 'projects', ?)`, eventID, projectID)

	clientID := a.exec(`INSERT INTO clients(name, company, created_at, updated_at) VALUES('Acme','Acme Inc',?,?)`, ts, ts)
	a.exec(`INSERT INTO deals(title, client_id, stage_id, value, created_at, updated_at) VALUES('Big Deal',?,4,5000,?,?)`, clientID, ts, ts)
	productID := a.exec(`INSERT INTO products(name, price, created_at, updated_at) VALUES('Widget',12.5,?,?)`, ts, ts)
	invoiceID := a.exec(`INSERT INTO invoices(number, client_id, issue_date, created_at, updated_at) VALUES('INV-100',?,'2026-01-01',?,?)`, clientID, ts, ts)
	a.exec(`INSERT INTO invoice_items(invoice_id, description, quantity, unit_price, product_id) VALUES(?, 'Widget x2', 2, 12.5, ?)`, invoiceID, productID)
	a.exec(`INSERT INTO payments(invoice_id, date, amount, created_at) VALUES(?,'2026-01-05',25,?)`, invoiceID, ts)
	catID := a.exec(`INSERT INTO money_categories(name) VALUES('Ops')`)
	a.exec(`INSERT INTO money_entries(date, kind, amount, category_id, client_id, project_id, receipt_id, created_at, updated_at) VALUES('2026-01-05','expense',25,?,?,?,0,?,?)`, catID, clientID, projectID, ts, ts)
	a.exec(`INSERT INTO time_entries(project_id, task_id, client_id, description, start_at, created_at, updated_at) VALUES(?,?,?,'Work','2026-01-05T09:00:00Z',?,?)`, projectID, taskID, clientID, ts, ts)

	wbID := a.exec(`INSERT INTO whiteboards(title, created_at, updated_at) VALUES('Flow',?,?)`, ts, ts)
	n1 := a.exec(`INSERT INTO whiteboard_nodes(board_id, kind, title, created_at, updated_at) VALUES(?,'shape','Start',?,?)`, wbID, ts, ts)
	n2 := a.exec(`INSERT INTO whiteboard_nodes(board_id, kind, title, linked_module, linked_id, created_at, updated_at) VALUES(?,'card','Project card','projects',?,?,?)`, wbID, projectID, ts, ts)
	a.exec(`INSERT INTO whiteboard_edges(board_id, from_node_id, to_node_id, created_at, updated_at) VALUES(?,?,?,?,?)`, wbID, n1, n2, ts, ts)

	tagID := a.exec(`INSERT INTO tags(name, color) VALUES('Urgent','#f00')`)
	a.exec(`INSERT INTO tag_links(tag_id, entity_module, entity_id) VALUES(?, 'projects', ?)`, tagID, projectID)
	a.exec(`INSERT INTO tag_links(tag_id, entity_module, entity_id) VALUES(?, 'todos', ?)`, tagID, taskID)

	if sum := a.sync(); sum.Pushed == 0 {
		t.Fatalf("expected data to be pushed, summary=%+v", sum)
	}
	b.sync()

	// Verify rows and reference remapping on B.
	checkEq := func(label string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: got %v want %v", label, got, want)
		}
	}
	bProject := b.scalarInt(`SELECT id FROM projects WHERE name='Launch'`)
	checkEq("project task ref", b.str(`SELECT project_id FROM tasks WHERE title='Write docs'`), bProject)
	checkEq("task reminder local-only default", b.str(`SELECT reminder_fired_at FROM tasks WHERE title='Write docs'`), "")
	checkEq("comment parent", b.count(`SELECT COUNT(*) FROM task_comments WHERE task_id = (SELECT id FROM tasks WHERE title='Write docs')`), 1)
	checkEq("collaborator parent", b.str(`SELECT project_id FROM project_collaborators`), bProject)
	checkEq("project update parent", b.str(`SELECT project_id FROM project_updates`), bProject)
	bHabit := b.scalarInt(`SELECT id FROM habits WHERE name='Run'`)
	checkEq("habit log ref", b.str(`SELECT habit_id FROM habit_logs`), bHabit)
	checkEq("habit log natural dedupe count", b.count(`SELECT COUNT(*) FROM habit_logs`), 1)
	bNote := b.scalarInt(`SELECT id FROM notes WHERE title='Note One'`)
	checkEq("note notebook ref", b.scalarInt(`SELECT notebook_id FROM notes WHERE id=?`, bNote), b.scalarInt(`SELECT id FROM notebooks WHERE name='Shared'`))
	checkEq("note link ref", b.scalarInt(`SELECT to_id FROM note_links`), bProject)
	checkEq("note link from", b.scalarInt(`SELECT from_note_id FROM note_links`), bNote)
	checkEq("brainstorm ref", b.scalarInt(`SELECT note_id FROM brainstorm_cards`), bNote)
	bSkill := b.scalarInt(`SELECT id FROM skills WHERE name='Go'`)
	checkEq("skill log ref", b.str(`SELECT skill_id FROM skill_logs`), bSkill)
	checkEq("cert skill ref", b.str(`SELECT skill_id FROM skill_certificates`), bSkill)
	bEvent := b.scalarInt(`SELECT id FROM events WHERE uid='evt-1'`)
	checkEq("event link event", b.str(`SELECT event_id FROM event_links`), bEvent)
	checkEq("event link entity", b.str(`SELECT entity_id FROM event_links`), bProject)
	checkEq("event natural count", b.count(`SELECT COUNT(*) FROM events`), 1)
	bClient := b.scalarInt(`SELECT id FROM clients WHERE name='Acme'`)
	checkEq("deal client ref", b.str(`SELECT client_id FROM deals`), bClient)
	bDealStage := b.scalarInt(`SELECT stage_id FROM deals`)
	checkEq("deal stage seed existing", bDealStage, 4)
	bInvoice := b.scalarInt(`SELECT id FROM invoices WHERE number='INV-100'`)
	bProduct := b.scalarInt(`SELECT id FROM products WHERE name='Widget'`)
	checkEq("invoice item invoice", b.str(`SELECT invoice_id FROM invoice_items`), bInvoice)
	checkEq("invoice item product", b.str(`SELECT product_id FROM invoice_items`), bProduct)
	checkEq("payment invoice", b.str(`SELECT invoice_id FROM payments`), bInvoice)
	checkEq("money refs", fmt.Sprintf("%v|%v|%v", b.str(`SELECT category_id FROM money_entries`), b.str(`SELECT client_id FROM money_entries`), b.str(`SELECT project_id FROM money_entries`)),
		fmt.Sprintf("%v|%v|%v", b.scalarInt(`SELECT id FROM money_categories WHERE name='Ops'`), bClient, bProject))
	checkEq("time refs", fmt.Sprintf("%v|%v|%v", b.str(`SELECT project_id FROM time_entries`), b.str(`SELECT task_id FROM time_entries`), b.str(`SELECT client_id FROM time_entries`)),
		fmt.Sprintf("%v|%v|%v", bProject, b.scalarInt(`SELECT id FROM tasks WHERE title='Write docs'`), bClient))
	bWb := b.scalarInt(`SELECT id FROM whiteboards WHERE title='Flow'`)
	bNodes := b.count(`SELECT COUNT(*) FROM whiteboard_nodes WHERE board_id=?`, bWb)
	checkEq("whiteboard nodes", bNodes, 2)
	checkEq("whiteboard edge count", b.count(`SELECT COUNT(*) FROM whiteboard_edges`), 1)
	checkEq("whiteboard linked ref", b.scalarInt(`SELECT linked_id FROM whiteboard_nodes WHERE kind='card'`), bProject)
	checkEq("tag links count", b.count(`SELECT COUNT(*) FROM tag_links`), 2)
	checkEq("tag link project", b.count(`SELECT COUNT(*) FROM tag_links WHERE tag_id=(SELECT id FROM tags WHERE name='Urgent') AND entity_module='projects' AND entity_id=?`, bProject), 1)
	checkEq("tag link task", b.count(`SELECT COUNT(*) FROM tag_links WHERE tag_id=(SELECT id FROM tags WHERE name='Urgent') AND entity_module='todos' AND entity_id=(SELECT id FROM tasks WHERE title='Write docs')`), 1)

	// Concurrent edit: A's later edit wins and converges on both devices.
	a.now = base.Add(5 * time.Second)
	a.exec(`UPDATE tasks SET title='A edit' WHERE id = ?`, taskID)
	b.now = base.Add(4 * time.Second)
	b.exec(`UPDATE tasks SET title='B edit' WHERE id = (SELECT id FROM tasks WHERE title='Write docs')`)
	b.sync()
	aSync := a.sync()
	if aSync.Conflicts == 0 {
		t.Errorf("expected conflict count on A, got %+v", aSync)
	}
	checkEq("A conflict winner", a.str(`SELECT title FROM tasks WHERE id=?`, taskID), "A edit")
	b.sync()
	checkEq("B converged title", b.str(`SELECT title FROM tasks WHERE id = (SELECT id FROM tasks WHERE title='Write docs' OR title='A edit' OR title='B edit')`), "A edit")
	checkEq("only one task", b.count(`SELECT COUNT(*) FROM tasks`), 1)

	// Offline error is recorded, then recovers with no local loss.
	b.now = base.Add(6 * time.Second)
	b.exec(`SELECT 1`)
	b.svc.SetRemoteFactory(func(RemoteConfig) (Remote, error) { return remote, nil })
	remote.failList = errors.New("offline right now")
	if err := b.syncErr(); err == nil {
		t.Fatal("expected offline sync error")
	}
	remote.failList = nil
	st, _ := b.svc.Status()
	if !strings.Contains(st.LastError, "offline right now") {
		t.Errorf("last error not recorded: %q", st.LastError)
	}
	if st.LastSyncAt == "" {
		t.Error("last sync timestamp missing after earlier success")
	}
	b.sync()
	st, _ = b.svc.Status()
	if st.LastError != "" {
		t.Errorf("last error not cleared: %q", st.LastError)
	}

	// Delete propagates via tombstones, including cascaded child rows.
	a.now = base.Add(10 * time.Second)
	a.exec(`DELETE FROM tasks WHERE id = ?`, taskID)
	a.sync()
	b.sync()
	b.sync()
	checkEq("task deleted on B", b.count(`SELECT COUNT(*) FROM tasks`), 0)
	checkEq("task comments deleted on B", b.count(`SELECT COUNT(*) FROM task_comments`), 0)
	checkEq("task checklist deleted on B", b.count(`SELECT COUNT(*) FROM task_checklist_items`), 0)

	// Delete vs concurrent newer edit: the edit resurrects the row.
	a.now = base.Add(20 * time.Second)
	a.exec(`DELETE FROM notebooks WHERE id = ?`, notebookID)
	b.now = base.Add(30 * time.Second)
	b.exec(`UPDATE notebooks SET name='B newer' WHERE name='Shared'`)
	b.sync()
	a.sync()
	a.sync()
	checkEq("resurrected notebook on A", a.count(`SELECT COUNT(*) FROM notebooks WHERE name='B newer'`), 1)
	b.sync()
	checkEq("resurrected notebook count on B", b.count(`SELECT COUNT(*) FROM notebooks`), 1)

	// Newer delete wins over an older edit on the other device.
	a.now = base.Add(50 * time.Second)
	a.exec(`DELETE FROM notebooks WHERE name='B newer'`)
	a.sync()
	b.now = base.Add(40 * time.Second)
	b.exec(`UPDATE notebooks SET name='stale edit' WHERE name='B newer'`)
	b.sync()
	checkEq("newer delete wins on B", b.count(`SELECT COUNT(*) FROM notebooks`), 0)
	a.sync()
	checkEq("newer delete wins on A", a.count(`SELECT COUNT(*) FROM notebooks`), 0)

	// CAS conflict triggers a retry and eventually succeeds.
	a.now = base.Add(60 * time.Second)
	a.exec(`UPDATE projects SET name='Launch v2' WHERE id=?`, projectID)
	remote.conflictOnce = true
	sum := a.sync()
	if sum.Retries == 0 {
		t.Errorf("expected retry in summary: %+v", sum)
	}
	b.sync()
	checkEq("CAS retry propagated", b.str(`SELECT name FROM projects WHERE name LIKE 'Launch%'`), "Launch v2")
}

func TestSeedRowsAdoptRemoteChanges(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	// Both devices start with pristine seed rows; neither should upload them.
	a.sync()
	b.sync()
	if len(remote.objects) != 0 {
		t.Fatalf("pristine seeds should not be uploaded, got %d objects", len(remote.objects))
	}
	// A customizes the seeded won stage and the personal calendar book.
	a.now = base.Add(2 * time.Second)
	a.exec(`UPDATE deal_stages SET name='Closed Won' WHERE id=5`)
	a.exec(`UPDATE calendar_books SET name='My Calendar' WHERE id=1`)
	a.sync()

	b.now = base.Add(3 * time.Second)
	b.sync()
	if got := b.str(`SELECT name FROM deal_stages WHERE id=5`); got != "Closed Won" {
		t.Fatalf("seed stage not adopted on B: %q", got)
	}
	if n := b.count(`SELECT COUNT(*) FROM deal_stages`); n != 6 {
		t.Fatalf("deal stages duplicated: %d", n)
	}
	if got := b.str(`SELECT name FROM calendar_books WHERE id=1`); got != "My Calendar" {
		t.Fatalf("calendar book not adopted on B: %q", got)
	}
	if n := b.count(`SELECT COUNT(*) FROM calendar_books`); n != 1 {
		t.Fatalf("calendar books duplicated: %d", n)
	}
	// B's pristine seed must not overwrite A's change on the next sync.
	a.sync()
	if got := a.str(`SELECT name FROM deal_stages WHERE id=5`); got != "Closed Won" {
		t.Fatalf("A seed overwritten by pristine B: %q", got)
	}
	// Seeds map to exactly the same UIDs on both devices.
	uidA := a.str(`SELECT uid FROM sync_local WHERE table_name='deal_stages' AND item_key='5'`)
	uidB := b.str(`SELECT uid FROM sync_local WHERE table_name='deal_stages' AND item_key='5'`)
	if uidA == "" || uidA != uidB {
		t.Fatalf("seed uid mismatch: %q %q", uidA, uidB)
	}
}

func TestNaturalKeyDedupeAndFreshDeviceRebind(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	// Both devices independently create the same tag and habit log identity.
	a.exec(`INSERT INTO tags(name, color) VALUES('Work','#111')`)
	b.exec(`INSERT INTO tags(name, color) VALUES('work','#111')`)
	a.exec(`INSERT INTO habits(name, created_at, updated_at) VALUES('Read','2026-01-01','2026-01-01')`)
	a.sync()
	b.sync()
	a.sync()
	if n := a.count(`SELECT COUNT(*) FROM tags`); n != 1 {
		t.Fatalf("duplicate natural-key tag on A: %d", n)
	}
	if n := b.count(`SELECT COUNT(*) FROM tags`); n != 1 {
		t.Fatalf("duplicate natural-key tag on B: %d", n)
	}
	// Delete the tag on A, sync, then create it again on A. The same natural
	// identity must be rebound instead of creating a second remote identity.
	a.exec(`DELETE FROM tags`)
	a.sync()
	b.sync()
	if b.count(`SELECT COUNT(*) FROM tags`) != 0 || a.count(`SELECT COUNT(*) FROM tags`) != 0 {
		t.Fatal("tag delete did not propagate")
	}
	a.exec(`INSERT INTO tags(name, color) VALUES('Work','#222')`)
	a.sync()
	b.sync()
	if got := b.str(`SELECT color FROM tags WHERE name='Work'`); got != "#222" {
		t.Fatalf("rebound natural key not synced: %q", got)
	}
	if n := b.count(`SELECT COUNT(*) FROM tags`); n != 1 {
		t.Fatalf("rebind created duplicates: %d", n)
	}
}
