package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
)

func decodeAutomationFromRaw(raw json.RawMessage) (ai.Automation, error) {
	var a ai.Automation
	if err := json.Unmarshal(raw, &a); err != nil {
		return ai.Automation{}, errors.New("could not read the automation")
	}
	if a.ID <= 0 {
		return ai.Automation{}, errors.New("could not find the automation")
	}
	return a, nil
}

// registerAutomationTools wires AI automations into the shared AI/MCP tool
// registry. Create/update/delete use the standard helpers so audit snapshots
// and undo work exactly like other modules.
func registerAutomationTools(reg *ai.Registry, svc *ai.Service) {
	if reg == nil || svc == nil {
		return
	}
	automationProps := map[string]string{
		"name":                tString,
		"prompt":              tString,
		"scheduleKind":        tString,
		"timeOfDay":           tString,
		"weekday":             tInteger,
		"dayOfMonth":          tInteger,
		"providerId":          tInteger,
		"model":               tString,
		"approvalPolicy":      tString,
		"deliverNotification": tBool,
		"deliverToday":        tBool,
		"deliverJournal":      tBool,
		"enabled":             tBool,
	}

	addRead(reg, "automations_list", "ai",
		"List AI automations with schedule fields, approval policy, delivery flags, enabled state and the computed next run.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			return svc.ListAutomations()
		})
	addRead(reg, "automations_get", "ai",
		"Get one AI automation by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetAutomation(id)
		})
	addCreate(reg, "automations_create", "ai",
		"Create a scheduled AI automation. scheduleKind: daily, weekdays, weekly (uses weekday 0=Sunday..6=Saturday) or monthly (uses dayOfMonth 1..31, clamped to the month length). timeOfDay is local HH:MM 24-hour (default 08:00). approvalPolicy: read_only (only read tools) or auto_approve (read and write tools; delete tools are never allowed). providerId 0 uses the first enabled provider; model empty uses the provider default model. Set enabled true to activate and enable at least one delivery: deliverNotification, deliverToday or deliverJournal.",
		s(automationProps, "name", "prompt"),
		func(in ai.AutomationInput) (ai.Automation, error) {
			in.ID = 0
			return svc.SaveAutomation(in)
		},
		func(after json.RawMessage) error {
			a, err := decodeAutomationFromRaw(after)
			if err != nil {
				return err
			}
			return svc.DeleteAutomation(a.ID)
		})
	updateProps := map[string]string{"id": tInteger}
	for k, v := range automationProps {
		updateProps[k] = v
	}
	addUpdate(reg, "automations_update", "ai",
		"Update an AI automation. Send id plus only the fields to change (name, prompt, scheduleKind, timeOfDay, weekday, dayOfMonth, providerId, model, approvalPolicy, deliverNotification, deliverToday, deliverJournal, enabled).",
		s(updateProps, "id"),
		svc.SaveAutomation, svc.GetAutomation)
	addDelete(reg, "automations_delete", "ai",
		"Delete an AI automation and its run history. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		svc.DeleteAutomation, svc.GetAutomation,
		func(in ai.AutomationInput) (ai.Automation, error) {
			in.ID = 0
			return svc.SaveAutomation(in)
		})
	reg.MustRegister(ai.Tool{
		Name: "automations_run_now", Module: "ai", Kind: ai.KindWrite,
		Description: "Run an AI automation immediately with the manual trigger and return the finished run (status, output, error, tool calls). Scheduled runs also appear in run history.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			res, err := svc.RunAutomation(ctx, id, "manual")
			if err != nil {
				return nil, err
			}
			return res, nil
		},
	})
	addRead(reg, "automations_runs", "ai",
		"List recent runs of an AI automation (newest first). automationId 0 lists runs for all automations. limit defaults to 20 and is capped at 100.",
		s(map[string]string{"automationId": tInteger, "limit": tInteger}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				AutomationID int64 `json:"automationId"`
				Limit        int   `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.ListAutomationRuns(in.AutomationID, in.Limit)
		})
}
