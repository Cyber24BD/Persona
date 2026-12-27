package app

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"persona/internal/ai"
	"persona/internal/analysis"
	"persona/internal/backup"
	"persona/internal/backupsync"
	"persona/internal/capture"
	"persona/internal/mcp"
	"persona/internal/modules"
	"persona/internal/modules/bookmarks"
	"persona/internal/modules/business"
	"persona/internal/modules/focus"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/media"
	"persona/internal/modules/money"
	"persona/internal/modules/notes"
	"persona/internal/modules/planner"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/skills"
	"persona/internal/modules/todos"
	"persona/internal/modules/whiteboards"
	"persona/internal/secrets"
	"persona/internal/server"
	"persona/internal/store"
)

// Version is the application version shown in the UI and logs.
const Version = "0.3.6"

// DefaultPort is Persona's fixed local server port (MCP endpoint).
const DefaultPort = 11436

// Config controls how the runtime is created.
type Config struct {
	PortOverride    int
	DataDirOverride string
}

// Runtime bundles all long-lived Persona services.
type Runtime struct {
	Paths       Paths
	Store       *store.Store
	Registry    *modules.Registry
	Server      *server.Server
	Projects    *projects.Service
	Todos       *todos.Service
	Habits      *habits.Service
	Journal     *journal.Service
	Goals       *goals.Service
	Notes       *notes.Service
	Bookmarks   *bookmarks.Service
	Media       *media.Service
	Skills      *skills.Service
	Schedule    *schedule.Service
	Business    *business.Service
	Money       *money.Service
	Whiteboards *whiteboards.Service
	Planner     *planner.Service
	Focus       *focus.Service
	Secrets     *secrets.Store
	AI          *ai.Service
	MCP         *mcp.Service
	Analysis    *analysis.Service
	Backup      *backup.Service
	BackupSync  *backupsync.Service
	Capture     *capture.Service

	closeOnce sync.Once
	closeErr  error

	lockMu       sync.Mutex
	lockFailed   int
	lockUntil    time.Time
	lockUnlocked bool
}

// Start resolves paths, opens the database, runs migrations, starts modules
// and prepares the local server. Call Server.Start to actually listen.
func Start(cfg Config) (*Runtime, error) {
	paths, err := ResolvePaths(cfg.DataDirOverride)
	if err != nil {
		return nil, err
	}

	st, err := store.Open(paths.Database)
	if err != nil {
		return nil, err
	}
	if err := st.MigrateCore(); err != nil {
		_ = st.Close()
		return nil, err
	}

	projectsSvc := projects.NewService(st)
	secretsStore := secrets.New(paths.Fallback)
	todosSvc := todos.NewService(st)
	habitsSvc := habits.NewService(st)
	journalSvc := journal.NewService(st)
	journalSvc.SetDataDir(paths.DataDir)
	goalsSvc := goals.NewService(st)
	notesSvc := notes.NewService(st, paths.DataDir)
	bookmarksSvc := bookmarks.NewService(st, paths.DataDir)
	mediaSvc := media.NewService(st)
	skillsSvc := skills.NewService(st, paths.DataDir)
	scheduleSvc := schedule.NewService(st)
	scheduleSvc.SetSecretStore(secretsStore)
	businessSvc := business.NewService(st, paths.DataDir)
	moneySvc := money.NewService(st)
	whiteboardsSvc := whiteboards.NewService(st)
	plannerSvc := planner.NewService(st)
	focusSvc := focus.NewService(st)
	focusSvc.SetTaskDirectory(NewFocusTaskAdapter(todosSvc))
	focusSvc.SetPlannerDirectory(NewFocusPlannerAdapter(plannerSvc))
	focusSvc.SetTimeLogger(NewFocusTimeAdapter(businessSvc))
	focusSvc.SetHabitLogger(NewFocusHabitAdapter(habitsSvc))
	todosSvc.SetProjectDirectory(projectsSvc)
	projectsSvc.SetCardStore(todosSvc)
	notesSvc.SetTaskCreator(noteTaskCreator{svc: todosSvc})
	notesSvc.SetProjectCreator(noteProjectCreator{svc: projectsSvc})
	notesSvc.SetSkillCreator(noteSkillCreator{svc: skillsSvc})
	scheduleSvc.SetLinkDirectory(scheduleLinkDirectory{projects: projectsSvc, todos: todosSvc, notes: notesSvc, skills: skillsSvc})
	businessSvc.SetDirectory(businessDirectory{projects: projectsSvc, todos: todosSvc})
	whiteboardsSvc.SetLinkDirectory(whiteboardLinkDirectory{
		projects: projectsSvc, todos: todosSvc, habits: habitsSvc, notes: notesSvc,
		skills: skillsSvc, schedule: scheduleSvc, business: businessSvc,
	})
	plannerSvc.SetTaskDirectory(plannerTaskDirectory{svc: todosSvc})

	aiSvc := ai.NewService(st, secretsStore)
	aiSvc.SetNoteSource(aiNoteSource{svc: notesSvc})
	captureSvc := capture.NewService(todosSvc, habitsSvc, notesSvc, scheduleSvc, goalsSvc)
	toolReg := BuildTools(projectsSvc, todosSvc, habitsSvc, notesSvc, skillsSvc, scheduleSvc, businessSvc, whiteboardsSvc, captureSvc, journalSvc, goalsSvc, aiSvc, plannerSvc)
	registerSearchTools(toolReg, searchServiceFor(st))
	registerMoneyTools(toolReg, moneySvc)
	registerBudgetTools(toolReg, businessSvc)
	registerFocusTools(toolReg, focusSvc)
	registerBookmarkTools(toolReg, bookmarksSvc)
	registerMediaTools(toolReg, mediaSvc)
	registerTimelineTools(toolReg, todosSvc)
	aiSvc.SetRegistry(toolReg)
	mcpSvc := mcp.NewService(st, secretsStore, aiSvc, Version)
	analysisSvc := analysis.NewService(st, aiSvc, filepath.Join(paths.DataDir, "exports"))
	rtCtx := context.Background()
	backupSvc := backup.NewService(st, nil, paths.DataDir, Version)
	backupSvc.SetContext(rtCtx)
	backupSvc.SetNoteExporter(func() (string, string, int, error) {
		res, err := notesSvc.ExportAllMarkdown()
		if err != nil {
			return "", "", 0, err
		}
		return res.Path, res.FileName, res.Count, nil
	})
	backupSyncSvc := backupsync.NewService(st, secretsStore, paths.DataDir)
	backupSyncSvc.SetContext(rtCtx)
	// Lazy-download synced attachment placeholders when a preview is opened.
	notesSvc.SetAttachmentFetcher(func(id int64) error {
		return backupSyncSvc.EnsureAttachmentLocal(context.Background(), id)
	})
	skillsSvc.SetAttachmentFetcher(func(id int64) error {
		return backupSyncSvc.EnsureAttachmentLocal(context.Background(), id)
	})
	businessSvc.SetAttachmentFetcher(func(id int64) error {
		return backupSyncSvc.EnsureAttachmentLocal(context.Background(), id)
	})
	journalSvc.SetAttachmentFetcher(func(id int64) error {
		return backupSyncSvc.EnsureAttachmentLocal(context.Background(), id)
	})

	registry := modules.NewRegistry(
		projects.NewModule(projectsSvc),
		todos.NewModule(todosSvc),
		habits.NewModule(habitsSvc),
		journal.NewModule(journalSvc),
		goals.NewModule(goalsSvc),
		notes.NewModule(notesSvc),
		bookmarks.NewModule(bookmarksSvc),
		media.NewModule(mediaSvc),
		skills.NewModule(skillsSvc),
		schedule.NewModule(scheduleSvc),
		business.NewModule(businessSvc),
		money.NewModule(moneySvc),
		whiteboards.NewModule(whiteboardsSvc),
		planner.NewModule(plannerSvc),
		focus.NewModule(focusSvc),
		ai.NewModule(aiSvc),
		mcp.NewModule(mcpSvc),
		analysis.NewModule(analysisSvc),
		backup.NewModule(backupSvc),
		backupsync.NewModule(backupSyncSvc),
	)
	backupSvc.SetRegistry(registry)
	if err := registry.ApplyMigrations(st); err != nil {
		_ = st.Close()
		return nil, err
	}

	port := cfg.PortOverride
	if port <= 0 {
		if raw, ok, _ := st.GetSetting("mcp_port"); ok {
			if n, convErr := strconv.Atoi(raw); convErr == nil && n >= 1024 && n <= 65535 {
				port = n
			}
		}
	}
	if port <= 0 {
		port = DefaultPort
	}

	srv := server.New(server.Options{
		Host:     "127.0.0.1",
		Port:     port,
		Version:  Version,
		Modules:  registry.Names(),
		MCP:      mcpSvc.Handler(),
		Disabled: !LocalServerSupported(),
	})
	mcpSvc.SetLocalServerAvailable(LocalServerSupported())
	mcpSvc.SetBaseURL(srv.BaseURL)

	if err := registry.StartAll(context.Background()); err != nil {
		_ = st.Close()
		return nil, err
	}

	return &Runtime{
		Paths:       paths,
		Store:       st,
		Registry:    registry,
		Server:      srv,
		Projects:    projectsSvc,
		Todos:       todosSvc,
		Habits:      habitsSvc,
		Journal:     journalSvc,
		Goals:       goalsSvc,
		Notes:       notesSvc,
		Bookmarks:   bookmarksSvc,
		Media:       mediaSvc,
		Skills:      skillsSvc,
		Schedule:    scheduleSvc,
		Business:    businessSvc,
		Money:       moneySvc,
		Whiteboards: whiteboardsSvc,
		Planner:     plannerSvc,
		Focus:       focusSvc,
		Secrets:     secretsStore,
		AI:          aiSvc,
		MCP:         mcpSvc,
		Analysis:    analysisSvc,
		Backup:      backupSvc,
		BackupSync:  backupSyncSvc,
		Capture:     captureSvc,
	}, nil
}

// aiNoteSource adapts the notes service for AI memory/RAG without the ai
// package importing notes.
type aiNoteSource struct{ svc *notes.Service }

func (a aiNoteSource) ListActiveNotes() ([]ai.NoteDoc, error) {
	notesList, err := a.svc.ListNotes(notes.NoteFilter{View: "all"})
	if err != nil {
		return nil, err
	}
	out := make([]ai.NoteDoc, 0, len(notesList))
	for _, n := range notesList {
		out = append(out, ai.NoteDoc{ID: n.ID, Title: n.Title, BodyMD: n.BodyMD, UpdatedAt: n.UpdatedAt})
	}
	return out, nil
}

func (a aiNoteSource) SearchNotes(query string, limit int) ([]ai.NoteDoc, error) {
	notesList, err := a.svc.SearchNotes(query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ai.NoteDoc, 0, len(notesList))
	for _, n := range notesList {
		out = append(out, ai.NoteDoc{ID: n.ID, Title: n.Title, BodyMD: n.BodyMD, UpdatedAt: n.UpdatedAt})
	}
	return out, nil
}

func (a aiNoteSource) GetNoteBrief(id int64) (ai.NoteDoc, bool) {
	detail, err := a.svc.GetNote(id)
	if err != nil {
		return ai.NoteDoc{}, false
	}
	n := detail.Note
	return ai.NoteDoc{ID: n.ID, Title: n.Title, BodyMD: n.BodyMD, UpdatedAt: n.UpdatedAt}, true
}

// noteTaskCreator adapts the todos service for idea-to-task conversion.
type noteTaskCreator struct{ svc *todos.Service }

func (a noteTaskCreator) CreateTaskFromIdea(title, description string) (int64, error) {
	t, err := a.svc.CreateTask(todos.TaskInput{Title: title, DescriptionMD: description, Status: "open"})
	if err != nil {
		return 0, err
	}
	return t.ID, nil
}

// noteProjectCreator adapts the projects service for idea-to-project conversion.
type noteProjectCreator struct{ svc *projects.Service }

func (a noteProjectCreator) CreateProjectFromIdea(name, description string) (int64, error) {
	p, err := a.svc.CreateProject(projects.ProjectInput{Name: name, DescriptionMD: description})
	if err != nil {
		return 0, err
	}
	return p.ID, nil
}

// noteSkillCreator adapts the skills service for idea-to-skill conversion.
type noteSkillCreator struct{ svc *skills.Service }

func (a noteSkillCreator) CreateSkillFromIdea(name, description string) (int64, error) {
	return a.svc.CreateSkillFromIdea(name, description)
}

// scheduleLinkDirectory resolves event link labels using the owning modules.
type scheduleLinkDirectory struct {
	projects *projects.Service
	todos    *todos.Service
	notes    *notes.Service
	skills   *skills.Service
}

func (d scheduleLinkDirectory) DescribeLink(module string, id int64) (string, bool) {
	switch module {
	case "projects":
		if p, err := d.projects.GetProject(id); err == nil {
			return p.Name, true
		}
	case "todos":
		if t, err := d.todos.GetTask(id); err == nil {
			return t.Title, true
		}
	case "notes":
		if d, err := d.notes.GetNote(id); err == nil {
			title := d.Note.Title
			if title == "" {
				title = "Untitled note"
			}
			return title, true
		}
	case "skills":
		if sk, err := d.skills.GetSkill(id); err == nil {
			return sk.Skill.Name, true
		}
	}
	return "", false
}

// businessDirectory resolves soft links from business records to projects and
// tasks without importing other modules.
type businessDirectory struct {
	projects *projects.Service
	todos    *todos.Service
}

func (d businessDirectory) ProjectName(id int64) (string, bool) {
	if p, err := d.projects.GetProject(id); err == nil {
		return p.Name, true
	}
	return "", false
}

func (d businessDirectory) TaskTitle(id int64) (string, bool) {
	if t, err := d.todos.GetTask(id); err == nil {
		return t.Title, true
	}
	return "", false
}

// whiteboardLinkDirectory resolves entity links on whiteboard cards.
type whiteboardLinkDirectory struct {
	projects *projects.Service
	todos    *todos.Service
	habits   *habits.Service
	notes    *notes.Service
	skills   *skills.Service
	schedule *schedule.Service
	business *business.Service
}

func (d whiteboardLinkDirectory) DescribeLink(module string, id int64) (string, string, bool) {
	switch module {
	case "projects":
		if p, err := d.projects.GetProject(id); err == nil {
			return p.Name, "Project · " + p.Status, true
		}
	case "todos":
		if t, err := d.todos.GetTask(id); err == nil {
			sub := "Task"
			if t.ProjectName != "" {
				sub += " · " + t.ProjectName
			}
			return t.Title, sub, true
		}
	case "habits":
		if h, err := d.habits.GetHabit(id, time.Now().Format("2006-01-02")); err == nil {
			return h.Habit.Name, "Habit", true
		}
	case "skills":
		if sk, err := d.skills.GetSkill(id); err == nil {
			sub := "Skill"
			if sk.Skill.Category != "" {
				sub += " · " + sk.Skill.Category
			}
			return sk.Skill.Name, sub, true
		}
	case "notes":
		if n, err := d.notes.GetNote(id); err == nil {
			title := n.Note.Title
			if title == "" {
				title = "Untitled note"
			}
			sub := "Note"
			if n.Note.Type == "brainstorm" {
				sub = "Brainstorm board"
			}
			return title, sub, true
		}
	case "schedule":
		if ev, err := d.schedule.GetEvent(id); err == nil {
			return ev.Title, "Event", true
		}
	case "business", "business_client":
		if c, err := d.business.GetClient(id); err == nil {
			sub := "Client"
			if c.Company != "" {
				sub += " · " + c.Company
			}
			return c.Name, sub, true
		}
	case "business_deal":
		if deal, err := d.business.GetDeal(id); err == nil {
			sub := "Deal"
			if deal.StageName != "" {
				sub += " · " + deal.StageName
			}
			return deal.Title, sub, true
		}
	case "business_invoice":
		if inv, err := d.business.GetInvoice(id); err == nil {
			return inv.Number, "Invoice · " + inv.Status, true
		}
	case "business_product":
		if p, err := d.business.GetProduct(id); err == nil {
			return p.Name, "Product", true
		}
	}
	return "", "", false
}

// Close releases resources held by the runtime. It is safe to call twice.
func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		if r.Registry != nil {
			_ = r.Registry.StopAll(context.Background())
		}
		if r.Server != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = r.Server.Shutdown(ctx)
			cancel()
		}
		if r.Store != nil {
			r.closeErr = r.Store.Close()
		}
	})
	return r.closeErr
}
