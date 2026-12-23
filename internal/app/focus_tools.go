package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
	"persona/internal/modules/focus"
)

// registerFocusTools wires focus/pomodoro session operations into the AI/MCP
// tool registry.
func registerFocusTools(reg *ai.Registry, svc *focus.Service) {
	if svc == nil || reg == nil {
		return
	}

	addRead(reg, "focus_list_sessions", "focus",
		"List focus/Pomodoro sessions newest first. Optional from/to local dates (YYYY-MM-DD), taskId, projectId, state (running, paused, completed, cancelled) and limit (default 50, max 200).",
		s(map[string]string{
			"from": tString, "to": tString, "taskId": tInteger, "projectId": tInteger, "state": tString, "limit": tInteger,
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f focus.SessionFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.ListSessions(f)
		})
	addRead(reg, "focus_get_session", "focus", "Get one focus session by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetSession(id)
		})
	addRead(reg, "focus_active_session", "focus", "Get the currently running or paused focus session, if any.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			sess, err := svc.GetActiveSession()
			if err != nil {
				return nil, err
			}
			if sess == nil {
				return map[string]any{"active": nil}, nil
			}
			return sess, nil
		})
	addRead(reg, "focus_today_summary", "focus",
		"Focus summary for a local date (YYYY-MM-DD, default today): sessions, completed, cancelled, focus minutes, best session, current streak and the active session.",
		s(map[string]string{"date": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Date string `json:"date"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.TodaySummary(in.Date)
		})
	addRead(reg, "focus_stats", "focus",
		"Focus stats for a local date range (YYYY-MM-DD; default last 30 days ending today): total/completed/cancelled sessions, focus minutes, average minutes, completion rate, best session and current streak.",
		s(map[string]string{"from": tString, "to": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.Stats(in.From, in.To)
		})
	addRead(reg, "focus_get_settings", "focus", "Get the default focus session length and break length in minutes.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.GetSettings() })

	addCreate(reg, "focus_start_session", "focus",
		"Start a focus/Pomodoro session. Only one session can be active at a time. plannedMin 5-480 (default settings, initially 25), breakMin 0-120 (0 uses settings default 5; send -1 to disable breaks). Optional label, taskId, projectId, plannerBlockId and habitId. Completing the session logs a Business time entry, optionally checks in the habit and completes the linked planner block.",
		s(map[string]string{
			"label": tString, "taskId": tInteger, "projectId": tInteger, "plannerBlockId": tInteger,
			"habitId": tInteger, "plannedMin": tInteger, "breakMin": tInteger,
		}),
		svc.StartSession,
		func(after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the started focus session")
			}
			_, err := svc.CancelSession(id)
			return err
		})

	reg.MustRegister(ai.Tool{
		Name: "focus_pause_session", Module: "focus", Kind: ai.KindWrite,
		Description: "Pause the running focus session by id. Elapsed focus time is preserved.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.PauseSession(id)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the paused focus session")
			}
			_, err := svc.ResumeSession(id)
			return err
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "focus_resume_session", Module: "focus", Kind: ai.KindWrite,
		Description: "Resume a paused focus session by id.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.ResumeSession(id)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the resumed focus session")
			}
			_, err := svc.PauseSession(id)
			return err
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "focus_complete_session", Module: "focus", Kind: ai.KindWrite,
		Description: "Complete a running or paused focus session by id. Logs a Business time entry (sessions of at least one minute), optionally checks in the linked habit, completes the linked planner block and schedules the break reminder. Completion cannot be undone because time and habit logs are already written.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.CompleteSession(id)
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "focus_cancel_session", Module: "focus", Kind: ai.KindWrite,
		Description: "Cancel a running or paused focus session by id without logging time or a habit check-in.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.CancelSession(id)
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "focus_update_settings", Module: "focus", Kind: ai.KindWrite,
		Description: "Update default focus settings: plannedMin 5-480 and breakMin 0-120 (0 disables breaks by default). Send both fields.",
		InputSchema: s(map[string]string{"plannedMin": tInteger, "breakMin": tInteger}, "plannedMin", "breakMin"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in focus.FocusSettings
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.SaveSettings(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			cur, err := svc.GetSettings()
			if err != nil {
				return nil, err
			}
			return json.Marshal(cur)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev focus.FocusSettings
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the previous focus settings")
			}
			_, err := svc.SaveSettings(prev)
			return err
		},
	})
}
