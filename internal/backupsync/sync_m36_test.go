package backupsync

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSyncFocusTerminalOnlyRefsAndLocalMarker(t *testing.T) {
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

	ts := "2026-06-01T09:00:00Z"
	projectID := a.exec(`INSERT INTO projects(name, created_at, updated_at) VALUES('Focus Project', ?, ?)`, ts, ts)
	taskID := a.exec(`INSERT INTO tasks(project_id, title, start_date, due_date, created_at, updated_at)
		VALUES(?, 'Focus task', '2026-06-01', '2026-06-03', ?, ?)`, projectID, ts, ts)
	habitID := a.exec(`INSERT INTO habits(name, created_at, updated_at) VALUES('Focus habit', ?, ?)`, ts, ts)
	blockID := a.exec(`INSERT INTO planner_blocks(date, start_min, end_min, title, created_at, updated_at)
		VALUES('2026-06-01', 540, 600, 'Plan block', ?, ?)`, ts, ts)
	timeEntryID := a.exec(`INSERT INTO time_entries(project_id, task_id, description, start_at, duration_minutes, created_at, updated_at)
		VALUES(?, ?, 'Focus logged time', '2026-06-01T09:00:00Z', 25, ?, ?)`, projectID, taskID, ts, ts)

	completedID := a.exec(`INSERT INTO focus_sessions(label, task_id, project_id, planner_block_id, habit_id,
		planned_min, break_min, focus_seconds, state, started_at, ended_at, paused_at, time_entry_id,
		habit_logged, break_due_at, break_fired_at, created_at, updated_at)
		VALUES('Deep work', ?, ?, ?, ?, 25, 5, 1500, 'completed', ?, ?, '', ?, 1,
		'2026-06-01T09:30:00Z', '2026-06-01T09:35:00Z', ?, ?)`,
		taskID, projectID, blockID, habitID, ts, "2026-06-01T09:25:00Z", timeEntryID, ts, ts)
	a.exec(`INSERT INTO focus_sessions(label, planned_min, break_min, focus_seconds, state, started_at, created_at, updated_at)
		VALUES('Running local', 25, 5, 0, 'running', ?, ?, ?)`, ts, ts, ts)
	a.exec(`INSERT INTO focus_sessions(label, planned_min, break_min, focus_seconds, state, started_at, paused_at, created_at, updated_at)
		VALUES('Paused local', 25, 5, 300, 'paused', ?, ?, ?, ?)`, ts, ts, ts, ts)
	a.exec(`INSERT INTO focus_sessions(label, planned_min, break_min, focus_seconds, state, started_at, ended_at, created_at, updated_at)
		VALUES('Cancelled sync', 25, 5, 120, 'cancelled', ?, ?, ?, ?)`, ts, ts, ts, ts)

	a.sync()
	b.sync()
	a.sync()

	// Running and paused sessions stay device-local so the other device's
	// ticker can never auto-complete them and duplicate time/habit side effects.
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions`); got != 2 {
		t.Fatalf("synced focus sessions = %d, want 2 (completed + cancelled)", got)
	}
	for _, label := range []string{"Running local", "Paused local"} {
		if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = ?`, label); got != 0 {
			t.Fatalf("non-terminal session %q was synced", label)
		}
	}
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions
		JOIN tasks t ON t.id = focus_sessions.task_id
		JOIN projects p ON p.id = focus_sessions.project_id
		JOIN planner_blocks pb ON pb.id = focus_sessions.planner_block_id
		JOIN habits h ON h.id = focus_sessions.habit_id
		JOIN time_entries te ON te.id = focus_sessions.time_entry_id
		WHERE focus_sessions.id = ? AND focus_sessions.label = 'Deep work'
		  AND focus_sessions.focus_seconds = 1500 AND focus_sessions.habit_logged = 1
		  AND focus_sessions.break_fired_at = ''
		  AND t.title = 'Focus task' AND p.name = 'Focus Project'
		  AND pb.title = 'Plan block' AND h.name = 'Focus habit'
		  AND te.description = 'Focus logged time'`, b.scalarInt(`SELECT id FROM focus_sessions WHERE label = 'Deep work'`)); got != 1 {
		t.Fatalf("completed focus session refs/values did not resolve on B")
	}
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = 'Cancelled sync' AND state = 'cancelled'`); got != 1 {
		t.Fatalf("cancelled focus session not synced: %d", got)
	}
	// tasks.start_date is synced.
	if got := b.str(`SELECT start_date FROM tasks WHERE title = 'Focus task'`); got != "2026-06-01" {
		t.Fatalf("tasks.start_date on B = %q", got)
	}

	// break_fired_at is local-only and must survive remote updates on B.
	b.exec(`UPDATE focus_sessions SET break_fired_at = '2026-06-01T09:35:00Z' WHERE label = 'Deep work'`)
	a.now = base.Add(time.Minute)
	a.exec(`UPDATE focus_sessions SET label = 'Deep work synced' WHERE label = 'Deep work'`)
	a.sync()
	b.now = base.Add(2 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = 'Deep work synced' AND break_fired_at = '2026-06-01T09:35:00Z'`); got != 1 {
		t.Fatalf("local break marker overwritten or update not synced: %d", got)
	}
	_ = completedID

	// A crafted/stale remote payload for a running session is skipped too.
	space := DeriveSpaceID(testKey)
	encKey := DeriveEncryptionKey(testKey, space)
	injectedUID := "injectedrunning001"
	injRaw, err := encodePayload(payloadDoc{
		V: payloadFormatVersion, Table: "focus_sessions", UID: injectedUID, Clock: base.Add(20 * time.Minute).UnixMilli(),
		Data: map[string]any{
			"label": "Injected run", "planned_min": float64(25), "break_min": float64(5),
			"focus_seconds": float64(0), "state": "running",
			"started_at": ts, "created_at": ts, "updated_at": ts,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	injKey := spaceObjectKey(space, "focus_sessions", injectedUID)
	injEnc, err := encryptObject(encKey, space, injKey, injRaw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.PutObject(context.Background(), injKey, injEnc, ""); err != nil {
		t.Fatal(err)
	}
	b.now = base.Add(6 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = 'Injected run'`); got != 0 {
		t.Fatalf("remote running focus payload was applied: %d", got)
	}

	// A newly started session on A is not pushed until it reaches a terminal
	// state; completing it later syncs exactly once with its side-effect refs.
	a.now = base.Add(3 * time.Minute)
	a.exec(`INSERT INTO focus_sessions(label, planned_min, break_min, focus_seconds, state, started_at, created_at, updated_at)
		VALUES('New run', 25, 5, 0, 'running', ?, ?, ?)`,
		"2026-06-01T12:03:00Z", "2026-06-01T12:03:00Z", "2026-06-01T12:03:00Z")
	a.sync()
	b.now = base.Add(4 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = 'New run'`); got != 0 {
		t.Fatalf("new running session was synced early: %d", got)
	}
	a.exec(`UPDATE focus_sessions SET state = 'completed', focus_seconds = 1500, ended_at = ?, updated_at = ? WHERE label = 'New run'`,
		"2026-06-01T12:28:00Z", "2026-06-01T12:28:00Z")
	a.sync()
	b.now = base.Add(5 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM focus_sessions WHERE label = 'New run' AND state = 'completed' AND focus_seconds = 1500`); got != 1 {
		t.Fatalf("completed transition was not synced: %d", got)
	}
	// Device-local provider ids must not sync as raw settings.
	for _, key := range []string{"ai_transcription_provider_id", "ai_embedding_provider_id"} {
		if isSyncableSettingKey(key) {
			t.Fatalf("local provider id setting %q must not sync", key)
		}
	}
}

func TestSyncTaskDependenciesNaturalKeyCascadeAndJournalAttachment(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	ts := "2026-06-02T09:00:00Z"
	projectID := a.exec(`INSERT INTO projects(name, created_at, updated_at) VALUES('Dep Project', ?, ?)`, ts, ts)
	taskA := a.exec(`INSERT INTO tasks(project_id, title, start_date, created_at, updated_at)
		VALUES(?, 'Task A', '2026-06-02', ?, ?)`, projectID, ts, ts)
	taskB := a.exec(`INSERT INTO tasks(project_id, title, start_date, due_date, created_at, updated_at)
		VALUES(?, 'Task B', '2026-06-03', '2026-06-05', ?, ?)`, projectID, ts, ts)
	taskC := a.exec(`INSERT INTO tasks(project_id, title, created_at, updated_at)
		VALUES(?, 'Task C', ?, ?)`, projectID, ts, ts)
	a.exec(`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, ?)`, taskA, taskB, ts)
	a.exec(`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, ?)`, taskB, taskC, ts)

	journalID := a.exec(`INSERT INTO journal_entries(entry_date, title, created_at, updated_at) VALUES('2026-06-02', 'Memo day', ?, ?)`, ts, ts)
	audio := []byte("fake webm audio memo bytes")
	stored := "0123456789abcdef0123456789abcdef.webm"
	dir := filepath.Join(a.dir, "attachments", "journal")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, stored), audio, 0o600); err != nil {
		t.Fatal(err)
	}
	a.exec(`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		VALUES('journal', ?, 'journal memo.webm', ?, 'audio/webm', ?, ?, ?)`,
		journalID, stored, len(audio), sha256Hex(audio), ts)

	a.sync()
	b.sync()
	a.sync()

	if got := b.count(`SELECT COUNT(*) FROM tasks WHERE start_date = '2026-06-02' AND title = 'Task A'`); got != 1 {
		t.Fatalf("task start_date not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM task_dependencies d
		JOIN tasks t ON t.id = d.task_id JOIN tasks p ON p.id = d.depends_on_task_id`); got != 2 {
		t.Fatalf("task dependencies synced = %d, want 2", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM task_dependencies d
		JOIN tasks t ON t.id = d.task_id JOIN tasks p ON p.id = d.depends_on_task_id
		WHERE t.title = 'Task A' AND p.title = 'Task B'`); got != 1 {
		t.Fatalf("resolved dependency Task A -> Task B missing on B: %d", got)
	}

	// Delete both edges on B, sync the tombstones, then recreate the same edge
	// independently on A and B. The natural key (task UID + blocker UID) must
	// deduplicate instead of creating two edges.
	b.exec(`DELETE FROM task_dependencies`)
	b.now = base.Add(time.Minute)
	b.sync()
	a.now = base.Add(2 * time.Minute)
	a.sync()
	if got := a.count(`SELECT COUNT(*) FROM task_dependencies`); got != 0 {
		t.Fatalf("delete did not propagate to A: %d", got)
	}
	aB := a.scalarInt(`SELECT id FROM tasks WHERE title = 'Task B'`)
	aA := a.scalarInt(`SELECT id FROM tasks WHERE title = 'Task A'`)
	bA := b.scalarInt(`SELECT id FROM tasks WHERE title = 'Task A'`)
	bB := b.scalarInt(`SELECT id FROM tasks WHERE title = 'Task B'`)
	a.exec(`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, '2026-06-02T10:00:00Z')`, aA, aB)
	b.exec(`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, '2026-06-02T10:00:05Z')`, bA, bB)
	a.now = base.Add(3 * time.Minute)
	a.sync()
	b.now = base.Add(4 * time.Minute)
	b.sync()
	a.now = base.Add(5 * time.Minute)
	a.sync()
	if got := a.count(`SELECT COUNT(*) FROM task_dependencies`); got != 1 {
		t.Fatalf("duplicate natural-key dependency on A: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM task_dependencies`); got != 1 {
		t.Fatalf("duplicate natural-key dependency on B: %d", got)
	}

	// Deleting the blocker on A cascades through the local FK and propagates
	// the task + edge deletions to B.
	a.exec(`DELETE FROM tasks WHERE id = ?`, aB)
	a.now = base.Add(6 * time.Minute)
	a.sync()
	b.now = base.Add(7 * time.Minute)
	b.sync()
	if got := a.count(`SELECT COUNT(*) FROM task_dependencies`); got != 0 {
		t.Fatalf("local cascade left dependencies: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM task_dependencies`); got != 0 {
		t.Fatalf("remote cascade left dependencies on B: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM tasks WHERE title = 'Task B'`); got != 0 {
		t.Fatalf("deleted blocker still present on B: %d", got)
	}

	// Journal audio memos use the shared attachments table with owner_module
	// "journal"; metadata syncs as a placeholder and the blob downloads on demand
	// into attachments/journal.
	if got := b.count(`SELECT COUNT(*) FROM attachments a JOIN journal_entries j ON j.id = a.owner_id
		WHERE a.owner_module = 'journal' AND j.title = 'Memo day' AND a.file_name = 'journal memo.webm'
		  AND a.mime = 'audio/webm' AND a.stored_name = ''`); got != 1 {
		t.Fatalf("synced journal attachment metadata wrong: %d", got)
	}
	bAttID := b.scalarInt(`SELECT id FROM attachments WHERE owner_module = 'journal'`)
	if err := b.svc.EnsureAttachmentLocal(context.Background(), bAttID); err != nil {
		t.Fatalf("download journal attachment: %v", err)
	}
	bStored := b.str(`SELECT stored_name FROM attachments WHERE id = ?`, bAttID)
	if bStored == "" {
		t.Fatal("journal attachment stored_name not set after download")
	}
	gotBytes, err := os.ReadFile(filepath.Join(b.dir, "attachments", "journal", bStored))
	if err != nil {
		t.Fatalf("read downloaded journal memo: %v", err)
	}
	if string(gotBytes) != string(audio) {
		t.Fatalf("downloaded journal memo content mismatch")
	}
}
