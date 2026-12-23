package todos

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/store"
)

type fakeProjectDirectory struct {
	meta   ProjectTimelineMeta
	names  map[int64]string
	colors map[int64]string
}

func (f fakeProjectDirectory) DefaultColumn(int64) (int64, int64, bool, error) {
	return 0, 0, false, nil
}
func (f fakeProjectDirectory) ColumnInfo(int64) (int64, int64, bool, error) { return 0, 0, false, nil }
func (f fakeProjectDirectory) FirstColumn(int64) (int64, bool, error)       { return 0, false, nil }
func (f fakeProjectDirectory) DoneColumn(int64) (int64, bool, error)        { return 0, false, nil }
func (f fakeProjectDirectory) ColumnDone(int64) (bool, error)               { return false, nil }
func (f fakeProjectDirectory) ProjectMetas() (map[int64]string, map[int64]string, error) {
	return f.names, f.colors, nil
}
func (f fakeProjectDirectory) ProjectTimelineMeta(projectID int64) (ProjectTimelineMeta, error) {
	if projectID <= 0 || projectID != f.meta.ID {
		return ProjectTimelineMeta{}, errors.New("project not found")
	}
	return f.meta, nil
}

func newInternalEnv(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	// Minimal stub tables for the project references of the tasks table.
	if _, err := st.DB().Exec(`
CREATE TABLE IF NOT EXISTS projects (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'active', start_date TEXT NOT NULL DEFAULT '', due_date TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS boards (id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER, name TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS board_columns (id INTEGER PRIMARY KEY AUTOINCREMENT, board_id INTEGER, name TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0, wip_limit INTEGER NOT NULL DEFAULT 0, is_done INTEGER NOT NULL DEFAULT 0);
INSERT INTO projects(id, name, status, start_date, due_date, color) VALUES(1, 'Internal Project', 'active', '2026-05-01', '2026-05-31', '#4f46e5');
`); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyModuleMigrations("todos", migrations); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st)
	svc.SetProjectDirectory(fakeProjectDirectory{
		meta:   ProjectTimelineMeta{ID: 1, Name: "Internal Project", Status: "active", StartDate: "2026-05-01", DueDate: "2026-05-31", Color: "#4f46e5"},
		names:  map[int64]string{1: "Internal Project"},
		colors: map[int64]string{1: "#4f46e5"},
	})
	return svc, st
}

func insertRawTask(t *testing.T, st *store.Store, projectID int64, title, status, startDate, dueDate, archivedAt string) int64 {
	t.Helper()
	res, err := st.DB().Exec(
		`INSERT INTO tasks(project_id, title, description_md, start_date, due_date, due_time, reminder_at, priority, status, repeat_rule, completed_at, position, created_at, updated_at, archived_at)
		 VALUES(?, ?, '', ?, ?, '', '', 0, ?, 'none', '', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', ?)`,
		nullID(projectID), title, startDate, dueDate, status, archivedAt,
	)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertRawDependency(t *testing.T, st *store.Store, taskID, dependsOnID int64) {
	t.Helper()
	if _, err := st.DB().Exec(
		`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, '2026-01-01T00:00:00Z')`,
		taskID, dependsOnID,
	); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationV3SchemaAndConstraints(t *testing.T) {
	_, st := newInternalEnv(t)

	if len(migrations) != 3 {
		t.Fatalf("migrations = %d, want 3", len(migrations))
	}
	if migrations[0].Version != 1 || migrations[1].Version != 2 {
		t.Fatalf("existing migrations changed: v1=%d v2=%d", migrations[0].Version, migrations[1].Version)
	}
	if migrations[2].Version != 3 || migrations[2].Name != "todos: task start dates and dependencies" {
		t.Fatalf("migration v3 = %+v", migrations[2])
	}
	// Re-applying is idempotent.
	if err := st.ApplyModuleMigrations("todos", migrations); err != nil {
		t.Fatalf("re-apply migrations: %v", err)
	}

	// tasks.start_date column exists as TEXT NOT NULL DEFAULT ''.
	rows, err := st.DB().Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		if name == "start_date" {
			found = true
			if ctype != "TEXT" || notnull != 1 || strings.Trim(dflt.String, "'") != "" || !dflt.Valid {
				t.Fatalf("start_date column = type %q notnull %d default %v", ctype, notnull, dflt)
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	_ = rows.Close()
	if !found {
		t.Fatal("tasks.start_date column missing")
	}

	// Dependency table indexes exist.
	idxRows, err := st.DB().Query(`PRAGMA index_list(task_dependencies)`)
	if err != nil {
		t.Fatal(err)
	}
	indexes := map[string]bool{}
	for idxRows.Next() {
		var seq, unique, partial int
		var name, origin string
		if err := idxRows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			_ = idxRows.Close()
			t.Fatal(err)
		}
		indexes[name] = true
	}
	if err := idxRows.Err(); err != nil {
		_ = idxRows.Close()
		t.Fatal(err)
	}
	_ = idxRows.Close()
	if !indexes["idx_task_dependencies_task"] || !indexes["idx_task_dependencies_depends"] {
		t.Fatalf("dependency indexes = %v", indexes)
	}

	a := insertRawTask(t, st, 0, "A", "open", "", "", "")
	b := insertRawTask(t, st, 0, "B", "open", "", "", "")
	c := insertRawTask(t, st, 0, "C", "open", "", "", "")

	// CHECK constraint rejects self-dependency at the DB level.
	if _, err := st.DB().Exec(
		`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, 'now')`, a, a,
	); err == nil {
		t.Fatal("expected CHECK constraint to reject self dependency")
	}
	// Valid edge, then UNIQUE rejects a duplicate.
	insertRawDependency(t, st, a, b)
	if _, err := st.DB().Exec(
		`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, 'now')`, a, b,
	); err == nil {
		t.Fatal("expected UNIQUE constraint to reject duplicate dependency")
	}
	// ON DELETE CASCADE removes edges when either endpoint task is deleted.
	insertRawDependency(t, st, b, c)
	if _, err := st.DB().Exec(`DELETE FROM tasks WHERE id = ?`, b); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM task_dependencies`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("dependencies after deleting blocker = %d, want 0", count)
	}
	insertRawDependency(t, st, a, c)
	if _, err := st.DB().Exec(`DELETE FROM tasks WHERE id = ?`, a); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM task_dependencies`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("dependencies after deleting dependent = %d, want 0", count)
	}
}

func TestTimelineCorruptCycleArchivedAndBlockedCapInternal(t *testing.T) {
	svc, st := newInternalEnv(t)
	today := "2026-05-10"

	// Corrupt/legacy cycle 1 -> 2 -> 3 -> 1 inserted directly.
	t1 := insertRawTask(t, st, 1, "One", "open", "2026-05-02", "2026-05-04", "")
	t2 := insertRawTask(t, st, 1, "Two", "open", "2026-05-05", "2026-05-06", "")
	t3 := insertRawTask(t, st, 1, "Three", "open", "", "2026-05-08", "")
	insertRawDependency(t, st, t1, t2)
	insertRawDependency(t, st, t2, t3)
	insertRawDependency(t, st, t3, t1)

	if _, err := svc.AddTaskDependency(t1, t3); err == nil || !strings.Contains(strings.ToLower(err.Error()), "circular") {
		t.Fatalf("expected cycle rejection on corrupt graph, got %v", err)
	}

	tl, err := svc.GetProjectTimeline(1, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Tasks) != 3 || len(tl.Dependencies) != 3 {
		t.Fatalf("cyclic timeline tasks/deps = %d/%d", len(tl.Tasks), len(tl.Dependencies))
	}
	cycles := 0
	for _, w := range tl.Warnings {
		if w.Kind == WarningCycle {
			cycles++
			if w.Severity != SeverityError {
				t.Fatalf("cycle warning severity = %q", w.Severity)
			}
		}
	}
	if cycles != 3 {
		t.Fatalf("cycle warnings = %d, want 3 (%+v)", cycles, tl.Warnings)
	}
	if len(tl.CriticalPath) != 0 || tl.CriticalDays != 0 {
		t.Fatalf("cyclic critical path = %v (%d)", tl.CriticalPath, tl.CriticalDays)
	}
	for _, task := range tl.Tasks {
		if task.ProjectedStart == "" || task.ProjectedEnd == "" {
			t.Fatalf("cyclic task missing projected dates: %+v", task)
		}
	}
	if tl.ProjectedEndDate == "" {
		t.Fatal("cyclic timeline should still compute projected project end")
	}

	// Archived tasks are excluded from lists, dependencies, cycle checks and
	// blocked warnings, and cannot receive new dependencies.
	active := insertRawTask(t, st, 1, "Active", "open", "2026-05-02", "2026-05-03", "")
	archived := insertRawTask(t, st, 1, "Archived", "open", "", "", "2026-01-01T00:00:00Z")
	insertRawDependency(t, st, active, archived)

	if _, err := svc.AddTaskDependency(t1, archived); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived blocker rejection, got %v", err)
	}
	if _, err := svc.AddTaskDependency(archived, t1); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived task rejection, got %v", err)
	}
	deps, err := svc.ListTaskDependencies(active)
	if err != nil {
		t.Fatal(err)
	}
	if len(deps.BlockedBy) != 0 || len(deps.Blocks) != 0 {
		t.Fatalf("archived dependency leaked into list: %+v", deps)
	}
	if _, err := svc.ListTaskDependencies(archived); err == nil {
		t.Fatal("expected archived task dependency list to fail like a missing task")
	}
	blocked, err := svc.ListBlockedTasks(today)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocked {
		if b.TaskID == active {
			t.Fatalf("archived blocker should not block Active: %+v", b)
		}
	}
	projDeps, err := svc.ListProjectDependencies(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range projDeps {
		if d.TaskID == archived || d.DependsOnTaskID == archived {
			t.Fatalf("archived dependency leaked into project list: %+v", d)
		}
	}
	tl, err = svc.GetProjectTimeline(1, today)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tl.Tasks {
		if task.ID == archived {
			t.Fatalf("archived task leaked into timeline: %+v", task)
		}
	}

	// Blocked task limit and deterministic ordering (50 tasks max).
	st2, err := store.Open(filepath.Join(t.TempDir(), "cap.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st2.Close() })
	if err := st2.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	if _, err := st2.DB().Exec(`
CREATE TABLE IF NOT EXISTS projects (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'active', start_date TEXT NOT NULL DEFAULT '', due_date TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS boards (id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER, name TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS board_columns (id INTEGER PRIMARY KEY AUTOINCREMENT, board_id INTEGER, name TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0, wip_limit INTEGER NOT NULL DEFAULT 0, is_done INTEGER NOT NULL DEFAULT 0);
`); err != nil {
		t.Fatal(err)
	}
	if err := st2.ApplyModuleMigrations("todos", migrations); err != nil {
		t.Fatal(err)
	}
	svc2 := NewService(st2)
	var firstDependent int64
	for i := 0; i < 55; i++ {
		blocker := insertRawTask(t, st2, 0, "Blocker", "open", "", "2026-05-10", "")
		dependent := insertRawTask(t, st2, 0, "Dependent", "open", "", "2026-06-01", "")
		if i == 0 {
			firstDependent = dependent
		}
		insertRawDependency(t, st2, dependent, blocker)
	}
	// A second, earlier-due blocker on the first task sorts before the late one.
	extraBlocker := insertRawTask(t, st2, 0, "Early blocker", "open", "", "2026-05-01", "")
	insertRawDependency(t, st2, firstDependent, extraBlocker)

	capped, err := svc2.ListBlockedTasks("2026-05-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(capped) != 50 {
		t.Fatalf("blocked cap = %d, want 50", len(capped))
	}
	if capped[0].TaskID != firstDependent || len(capped[0].Blockers) != 2 {
		t.Fatalf("first blocked task = %+v", capped[0])
	}
	if capped[0].Blockers[0].Title != "Early blocker" || capped[0].Blockers[1].Title != "Blocker" {
		t.Fatalf("blocker order = %+v", capped[0].Blockers)
	}
	for i := 1; i < len(capped); i++ {
		if capped[i].TaskID <= capped[i-1].TaskID {
			t.Fatalf("blocked order not ascending at %d: %d after %d", i, capped[i].TaskID, capped[i-1].TaskID)
		}
	}
	if _, err := svc2.ListBlockedTasks("bad-date"); err == nil {
		t.Fatal("expected invalid today error")
	}
}
