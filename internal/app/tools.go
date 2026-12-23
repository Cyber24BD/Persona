package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"persona/internal/ai"
	"persona/internal/capture"
	"persona/internal/modules/business"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/notes"
	"persona/internal/modules/planner"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/skills"
	"persona/internal/modules/todos"
	"persona/internal/modules/whiteboards"
)

const (
	tString  = `{"type":"string"}`
	tNumber  = `{"type":"number"}`
	tInteger = `{"type":"integer"}`
	tBool    = `{"type":"boolean"}`
	tTags    = `{"type":"array","items":{"type":"string"}}`
	tInts    = `{"type":"array","items":{"type":"integer"}}`
)

func objSchema(props map[string]string, required ...string) json.RawMessage {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	b, _ := json.Marshal(m)
	return b
}

type captureQuickInput struct {
	Text string `json:"text"`
}

func decodeMemoryFromRaw(raw json.RawMessage) (ai.Memory, error) {
	var m ai.Memory
	if err := json.Unmarshal(raw, &m); err != nil {
		return ai.Memory{}, errors.New("could not read the saved memory")
	}
	if m.ID <= 0 {
		return ai.Memory{}, errors.New("could not find the saved memory")
	}
	return m, nil
}

func decodeArgs(raw json.RawMessage, dst any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func idFrom(raw json.RawMessage) int64 {
	var probe struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &probe)
	return probe.ID
}

func mergeArgs[In any](raw json.RawMessage, current any) (In, error) {
	var in In
	base, err := json.Marshal(current)
	if err != nil {
		return in, err
	}
	dest := map[string]json.RawMessage{}
	_ = json.Unmarshal(base, &dest)
	patch := map[string]json.RawMessage{}
	if err := decodeArgs(raw, &patch); err != nil {
		return in, err
	}
	for k, v := range patch {
		dest[k] = v
	}
	merged, err := json.Marshal(dest)
	if err != nil {
		return in, err
	}
	if err := json.Unmarshal(merged, &in); err != nil {
		return in, fmt.Errorf("invalid arguments: %v", err)
	}
	return in, nil
}

func addRead(reg *ai.Registry, name, module, desc string, s json.RawMessage, h func(context.Context, json.RawMessage) (any, error)) {
	reg.MustRegister(ai.Tool{Name: name, Module: module, Kind: ai.KindRead, Description: desc, InputSchema: s, Handler: h})
}

func addCreate[In any, Out any](reg *ai.Registry, name, module, desc string, s json.RawMessage, create func(In) (Out, error), undo func(after json.RawMessage) error) {
	reg.MustRegister(ai.Tool{
		Name: name, Module: module, Kind: ai.KindWrite, Description: desc, InputSchema: s,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in In
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return create(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			if undo == nil {
				return errors.New("this action cannot be undone")
			}
			return undo(after)
		},
	})
}

func undoDelete(deleteFn func(int64) error) func(json.RawMessage) error {
	return func(after json.RawMessage) error {
		id := idFrom(after)
		if id <= 0 {
			return errors.New("could not find the created record")
		}
		return deleteFn(id)
	}
}

func addUpdate[In any, Out any](reg *ai.Registry, name, module, desc string, s json.RawMessage, update func(In) (Out, error), get func(int64) (Out, error)) {
	reg.MustRegister(ai.Tool{
		Name: name, Module: module, Kind: ai.KindWrite, Description: desc, InputSchema: s,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			cur, err := get(id)
			if err != nil {
				return nil, err
			}
			in, err := mergeArgs[In](raw, cur)
			if err != nil {
				return nil, err
			}
			return update(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			rec, err := get(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(rec)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var in In
			if err := json.Unmarshal(before, &in); err != nil {
				return errors.New("cannot read the previous record")
			}
			_, err := update(in)
			return err
		},
	})
}

func addDelete[In any, Out any](reg *ai.Registry, name, module, desc string, s json.RawMessage, del func(int64) error, get func(int64) (Out, error), create func(In) (Out, error)) {
	reg.MustRegister(ai.Tool{
		Name: name, Module: module, Kind: ai.KindDelete, Description: desc, InputSchema: s,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			if err := del(id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			rec, err := get(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(rec)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var in In
			if err := json.Unmarshal(before, &in); err != nil {
				return errors.New("cannot read the deleted record")
			}
			_, err := create(in)
			return err
		},
	})
}

func s(props map[string]string, required ...string) json.RawMessage {
	return objSchema(props, required...)
}

// BuildTools registers every module operation for AI chat (and MCP later).
func BuildTools(p *projects.Service, t *todos.Service, h *habits.Service, n *notes.Service, sk *skills.Service, sc *schedule.Service, b *business.Service, wb *whiteboards.Service, cap *capture.Service, j *journal.Service, g *goals.Service, mem *ai.Service, pl *planner.Service) *ai.Registry {
	reg := ai.NewRegistry()
	today := func() string { return time.Now().Format("2006-01-02") }

	// --- AI memory & notes RAG ---
	if mem != nil {
		addRead(reg, "ai_memory_list", "ai", "List persistent user memories and preferences the assistant remembers across chats.", s(map[string]string{}),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				return mem.ListMemories()
			})
		addCreate(reg, "ai_memory_add", "ai", "Save a persistent memory or preference the user asked you to remember. pinned memories sort first and are always included in the system prompt (max 4000 characters).",
			s(map[string]string{"content": tString, "pinned": tBool}, "content"),
			func(in ai.MemoryInput) (ai.Memory, error) { return mem.SaveMemory(in) },
			func(after json.RawMessage) error {
				m, err := decodeMemoryFromRaw(after)
				if err != nil {
					return err
				}
				return mem.DeleteMemory(m.ID)
			})
		addUpdate(reg, "ai_memory_update", "ai", "Update a persistent memory (content, pinned). Send id plus only the fields to change.",
			s(map[string]string{"id": tInteger, "content": tString, "pinned": tBool}, "id"),
			mem.SaveMemory, mem.GetMemory)
		reg.MustRegister(ai.Tool{
			Name: "ai_memory_delete", Module: "ai", Kind: ai.KindDelete,
			Description: "Delete a persistent user memory. Always asks approval.",
			InputSchema: s(map[string]string{"id": tInteger}, "id"),
			Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				if err := mem.DeleteMemory(id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
			Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				m, err := mem.GetMemory(id)
				if err != nil {
					return nil, err
				}
				return json.Marshal(m)
			},
			Undo: func(ctx context.Context, before, after json.RawMessage) error {
				var prev ai.Memory
				if err := json.Unmarshal(before, &prev); err != nil {
					return errors.New("cannot read the deleted memory")
				}
				_, err := mem.SaveMemory(ai.MemoryInput{Content: prev.Content, Pinned: prev.Pinned})
				return err
			},
		})
		addRead(reg, "notes_semantic_search", "notes", "Search notes semantically using configured embeddings (falls back to keyword search with a warning when embeddings are unavailable or notes are not indexed). Returns mode, warning and matching notes.",
			s(map[string]string{"query": tString, "limit": tInteger}, "query"),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				var in struct {
					Query string `json:"query"`
					Limit int    `json:"limit"`
				}
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				return mem.SearchNotesRAG(ctx, in.Query, in.Limit)
			})
	}

	// --- Quick Capture ---
	if cap != nil {
		addCreate(reg, "capture_quick", "capture",
			"Create a todo, calendar event, habit, note or goal from one natural-language sentence. Understands dates (today, tomorrow, friday, Jan 5, 2026-01-05), times (3pm, 15:30, noon), durations (for 1h, 30 min), repeats (every day, every weekday, every monday and wednesday, 3x a week, monthly), priorities (!low, !medium, !high, !urgent), tags (#tag), reminders (remind me 15m before) and explicit prefixes (note:, habit:, event:, goal:, quit:).",
			s(map[string]string{"text": tString}, "text"),
			func(in captureQuickInput) (capture.Result, error) {
				return cap.Create(in.Text)
			},
			func(after json.RawMessage) error {
				var res capture.Result
				if err := json.Unmarshal(after, &res); err != nil {
					return err
				}
				return cap.Undo(res)
			})
	}

	// --- Projects ---
	addRead(reg, "projects_list", "projects", "List projects with their status, dates and tags.", s(map[string]string{"status": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f projects.ProjectFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return p.ListProjects(f)
		})
	addRead(reg, "projects_get", "projects", "Get one project by id.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return p.GetProject(id)
		})
	addCreate(reg, "projects_create", "projects", "Create a project. It gets a board with To Do, Doing and Done columns.",
		s(map[string]string{"name": tString, "descriptionMd": tString, "color": tString, "icon": tString, "status": tString, "startDate": tString, "dueDate": tString, "clientId": tInteger, "pinned": tBool}, "name"),
		p.CreateProject, undoDelete(p.DeleteProject))
	addUpdate(reg, "projects_update", "projects", "Update a project. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "name": tString, "descriptionMd": tString, "color": tString, "icon": tString, "status": tString,
		"startDate": tString, "dueDate": tString, "clientId": tInteger, "pinned": tBool,
	}, "id"), p.UpdateProject, p.GetProject)
	addDelete(reg, "projects_delete", "projects", "Delete a project and all of its tasks. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		p.DeleteProject, p.GetProject, p.CreateProject)

	// --- Todos ---
	addRead(reg, "todos_list", "todos", "List tasks. view: all, today, upcoming, inbox, completed or project.", s(map[string]string{
		"view": tString, "projectId": tInteger, "tag": tString, "priority": tInteger, "search": tString,
	}), func(ctx context.Context, raw json.RawMessage) (any, error) {
		var f todos.TaskFilter
		if err := decodeArgs(raw, &f); err != nil {
			return nil, err
		}
		if strings.TrimSpace(f.View) == "" {
			f.View = "all"
		}
		return t.ListTasks(f)
	})
	addRead(reg, "todos_get", "todos", "Get one task by id.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return t.GetTask(id)
		})
	addCreate(reg, "todos_create", "todos", "Create a todo or a project task.",
		s(map[string]string{"title": tString, "descriptionMd": tString, "projectId": tInteger, "startDate": tString, "dueDate": tString, "dueTime": tString, "reminderAt": tString, "priority": tInteger, "status": tString, "repeatRule": tString, "tags": tTags}, "title"),
		t.CreateTask, undoDelete(t.DeleteTask))
	addUpdate(reg, "todos_update", "todos", "Update a task. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "title": tString, "descriptionMd": tString, "projectId": tInteger, "columnId": tInteger,
		"dueDate": tString, "dueTime": tString, "reminderAt": tString, "priority": tInteger, "status": tString, "repeatRule": tString, "tags": tTags, "startDate": tString,
	}, "id"), t.UpdateTask, t.GetTask)
	reg.MustRegister(ai.Tool{
		Name: "todos_complete", Module: "todos", Kind: ai.KindWrite,
		Description: "Mark a task done (moves board cards to the done column).", InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return t.CompleteTask(id)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			rec, err := t.GetTask(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(rec)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the task")
			}
			_, err := t.UncompleteTask(id)
			return err
		},
	})
	addDelete(reg, "todos_delete", "todos", "Delete a task. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		t.DeleteTask, t.GetTask, t.CreateTask)

	// --- Habits ---
	addRead(reg, "habits_list", "habits", "List habits with streaks and today's state.", s(map[string]string{"includeArchived": tBool}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				IncludeArchived bool `json:"includeArchived"`
			}
			_ = decodeArgs(raw, &in)
			return h.ListHabits(in.IncludeArchived)
		})
	addRead(reg, "habits_get", "habits", "Get one habit with stats, logs, slips, resisted urges and (for avoid habits) the harm analysis.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return h.GetHabit(id, today())
		})
	getHabit := func(id int64) (habits.Habit, error) {
		d, err := h.GetHabit(id, today())
		if err != nil {
			return habits.Habit{}, err
		}
		return d.Habit, nil
	}
	addCreate(reg, "habits_create", "habits", "Create a habit. targetType: check, count, duration or weekly. kind: build or avoid. For avoid habits set quitReason, harmPerSlip (harm points per slip) and harmPerMinute (harm points per minute).",
		s(map[string]string{"name": tString, "kind": tString, "targetType": tString, "unit": tString, "targetValue": tNumber, "timesPerWeek": tInteger, "reminderTime": tString, "startDate": tString, "notes": tString, "quitReason": tString, "harmPerSlip": tNumber, "harmPerMinute": tNumber}, "name"),
		h.CreateHabit, undoDelete(h.DeleteHabit))
	addUpdate(reg, "habits_update", "habits", "Update a habit. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "name": tString, "kind": tString, "targetType": tString, "unit": tString, "targetValue": tNumber,
		"timesPerWeek": tInteger, "reminderTime": tString, "startDate": tString, "notes": tString,
		"quitReason": tString, "harmPerSlip": tNumber, "harmPerMinute": tNumber,
	}, "id"), h.UpdateHabit, getHabit)
	reg.MustRegister(ai.Tool{
		Name: "habits_log", Module: "habits", Kind: ai.KindWrite,
		Description: "Save a check-in for a habit on a date (YYYY-MM-DD, default today). value 1 = done for check habits or stayed clean for avoid habits. For a slip on an avoid habit use habits_log_slip instead; a day with slips cannot be marked clean until they are removed.",
		InputSchema: s(map[string]string{"habitId": tInteger, "date": tString, "value": tNumber, "note": tString, "mood": tInteger}, "habitId"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in habits.LogInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return h.SetLog(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in habits.LogInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return json.Marshal(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var in habits.LogInput
			if err := json.Unmarshal(before, &in); err != nil {
				return errors.New("cannot read the check-in")
			}
			if in.Date == "" {
				in.Date = today()
			}
			return h.DeleteLog(in.HabitID, in.Date)
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "habits_log_slip", Module: "habits", Kind: ai.KindWrite,
		Description: "Log a slip (relapse) on an avoid habit. date YYYY-MM-DD (default today), time HH:MM, amount (how many times), durationMin (minutes spent), severity 1-5, trigger, moodBefore/moodAfter 1-5, note. Several slips per day are allowed.",
		InputSchema: s(map[string]string{"habitId": tInteger, "date": tString, "time": tString, "amount": tNumber, "durationMin": tNumber, "severity": tInteger, "trigger": tString, "moodBefore": tInteger, "moodAfter": tInteger, "note": tString}, "habitId"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in habits.SlipInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return h.SaveSlip(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in habits.SlipInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return json.Marshal(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var saved habits.HabitSlip
			if err := json.Unmarshal(after, &saved); err != nil {
				return errors.New("cannot read the slip")
			}
			if saved.ID <= 0 {
				return errors.New("slip was not saved")
			}
			return h.DeleteSlip(saved.ID)
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "habits_log_urge", Module: "habits", Kind: ai.KindWrite,
		Description: "Log an urge that was surfed or resisted on an avoid habit. date YYYY-MM-DD (default today), time HH:MM, intensity 1-5, trigger, note.",
		InputSchema: s(map[string]string{"habitId": tInteger, "date": tString, "time": tString, "intensity": tInteger, "trigger": tString, "note": tString}, "habitId"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in habits.UrgeInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return h.SaveUrge(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in habits.UrgeInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return json.Marshal(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var saved habits.HabitUrge
			if err := json.Unmarshal(after, &saved); err != nil {
				return errors.New("cannot read the urge")
			}
			if saved.ID <= 0 {
				return errors.New("urge was not saved")
			}
			return h.DeleteUrge(saved.ID)
		},
	})
	addDelete(reg, "habits_delete", "habits", "Delete a habit and its check-ins, slips and urge logs. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		h.DeleteHabit, getHabit, h.CreateHabit)

	// --- Goals ---
	if g != nil {
		addRead(reg, "goals_list", "goals", "List goals. status: current (default, excludes archived), all, active, completed, paused or archived. Optional category, period (year/quarter/month/custom), tag and search.", s(map[string]string{
			"status": tString, "category": tString, "period": tString, "tag": tString, "search": tString,
		}), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f goals.GoalFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return g.ListGoals(f)
		})
		addRead(reg, "goals_get", "goals", "Get one goal with milestones, tags and derived progress.", s(map[string]string{"id": tInteger}, "id"),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				return g.GetGoal(id)
			})
		addRead(reg, "goals_summary", "goals", "Goal dashboard stats: totals by status, due soon (30 days), overdue, average progress and category breakdown.", s(map[string]string{"today": tString}),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				var in struct {
					Today string `json:"today"`
				}
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Today) == "" {
					in.Today = today()
				}
				return g.Summary(in.Today)
			})
		getGoal := func(id int64) (goals.Goal, error) { return g.GetGoal(id) }
		goalProps := map[string]string{
			"title": tString, "descriptionMd": tString, "category": tString, "period": tString,
			"startDate": tString, "targetDate": tString, "status": tString, "progress": tInteger, "color": tString, "tags": tTags,
		}
		addCreate(reg, "goals_create", "goals", "Create a goal. period: year, quarter, month or custom. status: active, completed, paused or archived. progress 0-100.", s(goalProps, "title"),
			g.CreateGoal, undoDelete(g.DeleteGoal))
		updateProps := map[string]string{"id": tInteger}
		for k, v := range goalProps {
			updateProps[k] = v
		}
		addUpdate(reg, "goals_update", "goals", "Update a goal. Send id plus only the fields to change.", s(updateProps, "id"), g.UpdateGoal, getGoal)
		addUpdate(reg, "goals_set_progress", "goals", "Set manual goal progress 0-100. When a goal has milestones, progress is derived from completed milestones instead.", s(map[string]string{"id": tInteger, "progress": tInteger}, "id", "progress"), g.UpdateGoal, getGoal)
		addDelete(reg, "goals_delete", "goals", "Delete a goal and its milestones. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
			g.DeleteGoal, getGoal, g.CreateGoal)
		addCreate(reg, "goals_add_milestone", "goals", "Add a milestone to a goal. Completing all milestones completes the goal.",
			s(map[string]string{"goalId": tInteger, "title": tString, "done": tBool, "dueDate": tString, "position": tInteger}, "goalId", "title"),
			g.AddMilestone, undoDelete(g.DeleteMilestone))
		addUpdate(reg, "goals_update_milestone", "goals", "Update a milestone (title, done, dueDate, position). Send id plus only the fields to change.",
			s(map[string]string{"id": tInteger, "goalId": tInteger, "title": tString, "done": tBool, "dueDate": tString, "position": tInteger}, "id"),
			g.UpdateMilestone, g.GetMilestone)
		addDelete(reg, "goals_delete_milestone", "goals", "Delete a milestone from a goal. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
			g.DeleteMilestone, g.GetMilestone, g.AddMilestone)
	}

	// --- Journal ---
	if j != nil {
		addRead(reg, "journal_list_entries", "journal", "List daily journal entries newest first. Optional from/to (YYYY-MM-DD), search, tag, mood (1-5) and limit.", s(map[string]string{
			"from": tString, "to": tString, "search": tString, "tag": tString, "mood": tInteger, "limit": tInteger,
		}), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f journal.EntryFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return j.ListEntries(f)
		})
		addRead(reg, "journal_get_entry", "journal", "Get one journal entry by id.", s(map[string]string{"id": tInteger}, "id"),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				return j.GetEntry(id)
			})
		addRead(reg, "journal_get_by_date", "journal", "Get the journal entry for a date (YYYY-MM-DD, default today).", s(map[string]string{"date": tString}),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				var in struct {
					Date string `json:"date"`
				}
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Date) == "" {
					in.Date = today()
				}
				return j.GetEntryByDate(in.Date)
			})
		addRead(reg, "journal_summary", "journal", "Journal stats: total entries, current and best streaks, average mood and energy, entries written this month, mood counts and whether today is written.", s(map[string]string{"date": tString}),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				var in struct {
					Date string `json:"date"`
				}
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Date) == "" {
					in.Date = today()
				}
				return j.Summary(in.Date)
			})
		reg.MustRegister(ai.Tool{
			Name: "journal_save_entry", Module: "journal", Kind: ai.KindWrite,
			Description: "Create or update a daily journal entry. date YYYY-MM-DD (default today; one entry per day), title, mood 1-5, energy 1-5, gratitude, highlights, challenges, reflectionMd (Markdown), tags. Saving without id updates the existing entry for that date.",
			InputSchema: s(map[string]string{
				"id": tInteger, "date": tString, "title": tString, "mood": tInteger, "energy": tInteger,
				"gratitude": tString, "highlights": tString, "challenges": tString, "reflectionMd": tString, "tags": tTags,
			}),
			Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var in journal.EntryInput
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				return j.SaveEntry(in)
			},
			Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
				var in journal.EntryInput
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				var existing journal.Entry
				var err error
				if in.ID > 0 {
					existing, err = j.GetEntry(in.ID)
				} else {
					date := strings.TrimSpace(in.Date)
					if date == "" {
						date = today()
					}
					existing, err = j.GetEntryByDate(date)
				}
				if err != nil {
					return nil, nil // no previous entry: undo will delete the created one
				}
				return json.Marshal(existing)
			},
			Undo: func(ctx context.Context, before, after json.RawMessage) error {
				var saved journal.Entry
				if err := json.Unmarshal(after, &saved); err != nil || saved.ID <= 0 {
					return errors.New("cannot read the saved journal entry")
				}
				trimmed := strings.TrimSpace(string(before))
				if trimmed == "" || trimmed == "null" {
					return j.DeleteEntry(saved.ID)
				}
				var prev journal.EntryInput
				if err := json.Unmarshal(before, &prev); err != nil {
					return errors.New("cannot read the previous journal entry")
				}
				prev.ID = saved.ID
				_, err := j.SaveEntry(prev)
				return err
			},
		})
		reg.MustRegister(ai.Tool{
			Name: "journal_delete_entry", Module: "journal", Kind: ai.KindDelete,
			Description: "Delete a journal entry. Always asks approval.",
			InputSchema: s(map[string]string{"id": tInteger}, "id"),
			Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				if err := j.DeleteEntry(id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
			Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				e, err := j.GetEntry(id)
				if err != nil {
					return nil, err
				}
				return json.Marshal(e)
			},
			Undo: func(ctx context.Context, before, after json.RawMessage) error {
				var prev journal.EntryInput
				if err := json.Unmarshal(before, &prev); err != nil {
					return errors.New("cannot read the deleted journal entry")
				}
				prev.ID = 0
				_, err := j.SaveEntry(prev)
				return err
			},
		})
	}

	// --- Notes ---
	addRead(reg, "notes_graph", "notes", "Get the knowledge graph of active notes and resolved [[wiki]] links: nodes with notebook/color/degree and edges from/to note ids.", s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			return n.Graph()
		})
	addRead(reg, "notes_list", "notes", "List notes. view: all, pinned, brainstorm or archived.", s(map[string]string{"view": tString, "notebookId": tInteger}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f notes.NoteFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			if strings.TrimSpace(f.View) == "" {
				f.View = "all"
			}
			return n.ListNotes(f)
		})
	addRead(reg, "notes_search", "notes", "Search notes by text in title and body.", s(map[string]string{"query": tString, "limit": tInteger}, "query"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.Limit <= 0 || in.Limit > 50 {
				in.Limit = 20
			}
			return n.SearchNotes(in.Query, in.Limit)
		})
	addRead(reg, "notes_get", "notes", "Get one note with links, backlinks and attachments.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return n.GetNote(id)
		})
	addCreate(reg, "notes_create", "notes", "Create a Markdown note.",
		s(map[string]string{"title": tString, "bodyMd": tString, "notebookId": tInteger, "pinned": tBool, "color": tString, "type": tString, "tags": tTags}, "title"),
		n.CreateNote, undoDelete(n.DeleteNote))
	getNote := func(id int64) (notes.Note, error) {
		d, err := n.GetNote(id)
		if err != nil {
			return notes.Note{}, err
		}
		return d.Note, nil
	}
	addUpdate(reg, "notes_update", "notes", "Update a note. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "title": tString, "bodyMd": tString, "notebookId": tInteger, "pinned": tBool, "color": tString, "type": tString, "tags": tTags,
	}, "id"), n.UpdateNote, getNote)
	addDelete(reg, "notes_delete", "notes", "Delete a note. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		n.DeleteNote, getNote, n.CreateNote)

	// --- Skills ---
	addRead(reg, "skills_list", "skills", "List skills with status, progress and practice totals.", s(map[string]string{"status": tString, "category": tString, "search": tString, "includeArchived": tBool}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f skills.SkillFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return sk.ListSkills(f)
		})
	addRead(reg, "skills_get", "skills", "Get one skill with logs, goals, resources and certificates.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return sk.GetSkill(id)
		})
	addCreate(reg, "skills_create", "skills", "Create a skill.",
		s(map[string]string{"name": tString, "category": tString, "descriptionMd": tString, "color": tString, "icon": tString, "status": tString, "progress": tInteger, "level": tInteger, "startDate": tString, "targetDate": tString, "tags": tTags}, "name"),
		sk.CreateSkill, undoDelete(sk.DeleteSkill))
	getSkill := func(id int64) (skills.Skill, error) {
		d, err := sk.GetSkill(id)
		if err != nil {
			return skills.Skill{}, err
		}
		return d.Skill, nil
	}
	addUpdate(reg, "skills_update", "skills", "Update a skill. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "name": tString, "category": tString, "descriptionMd": tString, "color": tString, "icon": tString,
		"status": tString, "progress": tInteger, "level": tInteger, "startDate": tString, "targetDate": tString, "tags": tTags,
	}, "id"), sk.UpdateSkill, getSkill)
	reg.MustRegister(ai.Tool{
		Name: "skills_log", Module: "skills", Kind: ai.KindWrite,
		Description: "Log practice minutes and/or a progress change for a skill.",
		InputSchema: s(map[string]string{"skillId": tInteger, "date": tString, "minutes": tInteger, "progressDelta": tInteger, "note": tString}, "skillId"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in skills.SkillLogInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return sk.LogProgress(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the log entry")
			}
			return sk.DeleteSkillLog(id)
		},
	})
	addDelete(reg, "skills_delete", "skills", "Delete a skill with its logs. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		sk.DeleteSkill, getSkill, sk.CreateSkill)

	// --- Schedule ---
	addRead(reg, "events_list", "schedule", "List calendar events in a date range (YYYY-MM-DD or RFC 3339).", s(map[string]string{"start": tString, "end": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f schedule.EventFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return sc.ListEvents(f)
		})
	addRead(reg, "events_get", "schedule", "Get one calendar event by id.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return sc.GetEvent(id)
		})
	addCreate(reg, "events_create", "schedule", "Create a calendar event. Times are RFC 3339 or local YYYY-MM-DDTHH:MM.",
		s(map[string]string{"bookId": tInteger, "title": tString, "description": tString, "location": tString, "category": tString, "startAt": tString, "endAt": tString, "allDay": tBool, "color": tString, "rrule": tString, "rruleUntil": tString, "reminderMinutes": tInts}, "bookId", "title", "startAt"),
		sc.CreateEvent, undoDelete(sc.DeleteEvent))
	addUpdate(reg, "events_update", "schedule", "Update a manual calendar event. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "bookId": tInteger, "title": tString, "description": tString, "location": tString, "category": tString, "startAt": tString, "endAt": tString,
		"allDay": tBool, "color": tString, "rrule": tString, "rruleUntil": tString, "reminderMinutes": tInts,
	}, "id"), sc.UpdateEvent, sc.GetEvent)
	addDelete(reg, "events_delete", "schedule", "Delete a manual calendar event. Always asks approval.", s(map[string]string{"id": tInteger}, "id"),
		sc.DeleteEvent, sc.GetEvent, sc.CreateEvent)
	addRead(reg, "calendars_list", "schedule", "List calendar books (local and read-only ICS).", s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return sc.ListCalendarBooks() })

	// --- Business ---
	addRead(reg, "business_overview", "business", "Get the business dashboard: revenue, expenses, profit, invoices, pipeline, clients and time.", s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return b.Overview() })
	addRead(reg, "clients_list", "business", "List clients with contacts and counts.", s(map[string]string{"search": tString, "status": tString, "kind": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.ClientFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListClients(f)
		})
	addRead(reg, "clients_get", "business", "Get one client by id.", s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return b.GetClient(id)
		})
	addCreate(reg, "clients_create", "business", "Create a client.", s(map[string]string{
		"name": tString, "company": tString, "email": tString, "phone": tString, "website": tString, "address": tString,
		"kind": tString, "status": tString, "notesMd": tString, "tags": tTags,
	}, "name"), b.CreateClient, undoDelete(b.DeleteClient))
	addUpdate(reg, "clients_update", "business", "Update a client. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "name": tString, "company": tString, "email": tString, "phone": tString, "website": tString,
		"address": tString, "kind": tString, "status": tString, "notesMd": tString, "tags": tTags,
	}, "id"), b.UpdateClient, b.GetClient)
	addRead(reg, "deals_list", "business", "List deals in the pipeline. status: open, won, lost.", s(map[string]string{"stageId": tInteger, "clientId": tInteger, "status": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.DealFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListDeals(f)
		})
	addCreate(reg, "deals_create", "business", "Create a deal in the pipeline.", s(map[string]string{
		"title": tString, "clientId": tInteger, "stageId": tInteger, "value": tNumber, "probability": tInteger, "expectedCloseDate": tString, "notesMd": tString,
	}, "title"), b.CreateDeal, undoDelete(b.DeleteDeal))
	addUpdate(reg, "deals_update", "business", "Update a deal. Send id plus only the fields to change.", s(map[string]string{
		"id": tInteger, "title": tString, "clientId": tInteger, "stageId": tInteger, "value": tNumber, "probability": tInteger, "expectedCloseDate": tString, "notesMd": tString,
	}, "id"), b.UpdateDeal, b.GetDeal)
	addRead(reg, "invoices_list", "business", "List invoices with totals, payments and status.", s(map[string]string{"status": tString, "clientId": tInteger, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.InvoiceFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListInvoices(f)
		})
	itemSchema := `{"type":"array","items":{"type":"object","properties":{"description":{"type":"string"},"quantity":{"type":"number"},"unitPrice":{"type":"number"},"productId":{"type":"integer"}},"required":["description"]}}`
	addCreate(reg, "invoices_create", "business", "Create an invoice with line items. The number is automatic (INV-YYYY-NNNN).",
		s(map[string]string{"clientId": tInteger, "issueDate": tString, "dueDate": tString, "status": tString, "taxPct": tNumber, "discount": tNumber, "notesMd": tString, "items": itemSchema}, "items"),
		b.CreateInvoice, undoDelete(b.DeleteInvoice))
	addRead(reg, "money_list", "business", "List income and expense entries.", s(map[string]string{"kind": tString, "categoryId": tInteger, "clientId": tInteger, "from": tString, "to": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.MoneyFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListMoneyEntries(f)
		})
	addCreate(reg, "money_create", "business", "Record income or an expense. kind: income or expense.",
		s(map[string]string{"date": tString, "kind": tString, "amount": tNumber, "categoryId": tInteger, "clientId": tInteger, "projectId": tInteger, "accountLabel": tString, "notesMd": tString}, "kind", "amount"),
		b.CreateMoneyEntry, undoDelete(b.DeleteMoneyEntry))
	addRead(reg, "time_list", "business", "List tracked time entries.", s(map[string]string{"projectId": tInteger, "clientId": tInteger, "from": tString, "to": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.TimeEntryFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListTimeEntries(f)
		})
	addCreate(reg, "time_create", "business", "Add a manual time entry.",
		s(map[string]string{"projectId": tInteger, "taskId": tInteger, "clientId": tInteger, "description": tString, "date": tString, "startTime": tString, "durationMinutes": tInteger, "billable": tBool, "hourlyRate": tNumber, "invoiced": tBool}, "durationMinutes"),
		b.CreateTimeEntry, undoDelete(b.DeleteTimeEntry))
	reg.MustRegister(ai.Tool{
		Name: "time_start_timer", Module: "business", Kind: ai.KindWrite,
		Description: "Start the work timer. Only one timer can run at a time.",
		InputSchema: s(map[string]string{"projectId": tInteger, "taskId": tInteger, "clientId": tInteger, "description": tString, "billable": tBool, "hourlyRate": tNumber}),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in business.TimerStartInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return b.StartTimer(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the timer entry")
			}
			return b.DeleteTimeEntry(id)
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "time_stop_timer", Module: "business", Kind: ai.KindWrite,
		Description: "Stop a running timer by entry id.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return b.StopTimer(id)
		},
	})

	// --- Whiteboards ---
	if wb != nil {
		addRead(reg, "whiteboards_list", "whiteboards", "List planning whiteboards with node and link counts.", s(map[string]string{"search": tString, "pinnedOnly": tBool}),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				var f whiteboards.WhiteboardFilter
				if err := decodeArgs(raw, &f); err != nil {
					return nil, err
				}
				return wb.ListWhiteboards(f)
			})
		addRead(reg, "whiteboards_get", "whiteboards", "Get one whiteboard with all nodes and connectors.", s(map[string]string{"id": tInteger}, "id"),
			func(ctx context.Context, raw json.RawMessage) (any, error) {
				id := idFrom(raw)
				if id <= 0 {
					return nil, errors.New("id is required")
				}
				return wb.GetWhiteboard(id)
			})
		addCreate(reg, "whiteboards_create", "whiteboards",
			"Create a planning whiteboard. Optional template: blank, mindmap, business-model, project-roadmap, skill-roadmap, retrospective, swot, weekly-plan, strategy-page, project-tree, flowchart, kpi-dashboard.",
			s(map[string]string{"title": tString, "description": tString, "background": tString, "accent": tString, "pinned": tBool, "template": tString}, "title"),
			wb.CreateWhiteboard, func(after json.RawMessage) error {
				id := idFrom(after)
				if id <= 0 {
					return errors.New("could not find the created whiteboard")
				}
				return wb.DeleteWhiteboard(id)
			})
		getBoard := func(id int64) (whiteboards.Whiteboard, error) {
			detail, err := wb.GetWhiteboard(id)
			if err != nil {
				return whiteboards.Whiteboard{}, err
			}
			return detail.Whiteboard, nil
		}
		addUpdate(reg, "whiteboards_update", "whiteboards", "Update whiteboard title, description, background, accent or pinned state. Send id plus only the fields to change.",
			s(map[string]string{"id": tInteger, "title": tString, "description": tString, "background": tString, "accent": tString, "pinned": tBool}, "id"),
			wb.UpdateWhiteboard, getBoard)
		addCreate(reg, "whiteboards_add_node", "whiteboards",
			"Add a node to a whiteboard. kind: sticky, text, shape, frame, card, chart or embed. Shape kinds include round, rect, pill, ellipse, diamond, hexagon, triangle, parallelogram, document, cylinder, cloud, arrow_right, arrow_double, chevron_right, star5 and more. Chart types: bar, hbar, line, area, pie, donut, progress, funnel; body holds lines of 'Label | Value'. Embed types: image or iframe; body holds an http(s) URL. Link with linkedModule + linkedId (projects, todos, skills, notes, habits, schedule, business_client, business_deal, business_invoice, business_product).",
			s(map[string]string{
				"boardId": tInteger, "kind": tString, "shape": tString, "x": tNumber, "y": tNumber, "w": tNumber, "h": tNumber,
				"color": tString, "title": tString, "body": tString, "linkedModule": tString, "linkedId": tInteger,
				"linkedLabel": tString, "linkedSubtitle": tString, "z": tInteger,
			}, "boardId"),
			wb.CreateNode, undoDelete(wb.DeleteNode))
		addCreate(reg, "whiteboards_add_edge", "whiteboards",
			"Connect two whiteboard nodes with an arrow or line. style: solid, dashed or dotted.",
			s(map[string]string{
				"boardId": tInteger, "fromNodeId": tInteger, "toNodeId": tInteger, "label": tString, "color": tString,
				"style": tString, "arrowStart": tBool, "arrowEnd": tBool,
			}, "boardId", "fromNodeId", "toNodeId"),
			wb.CreateEdge, undoDelete(wb.DeleteEdge))
	}
	// --- Daily planner ---
	registerPlannerTools(reg, pl)
	// --- AI automations ---
	registerAutomationTools(reg, mem)
	return reg
}
