package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
	"persona/internal/modules/planner"
)

// registerPlannerTools wires daily planner operations into the AI/MCP tool
// registry.
func registerPlannerTools(reg *ai.Registry, pl *planner.Service) {
	if pl == nil {
		return
	}
	addRead(reg, "planner_list_day", "planner",
		"List the daily time-block plan for a date (YYYY-MM-DD, default today) with planned/free minutes and linked task details.",
		s(map[string]string{"date": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Date string `json:"date"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return pl.ListDay(in.Date)
		})
	addRead(reg, "planner_open_tasks", "planner", "List open tasks available to place into daily time blocks.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return pl.ListOpenTasks() })
	addCreate(reg, "planner_create_block", "planner",
		"Create a daily planner time block. Times are minutes from midnight (0-1440); blocks must not overlap and must be at least 5 minutes. kind: focus, task, admin, personal, break or block. Optional taskId links an open task; title defaults to the linked task title.",
		s(map[string]string{
			"date": tString, "startMin": tInteger, "endMin": tInteger, "title": tString,
			"notesMd": tString, "kind": tString, "color": tString, "taskId": tInteger, "done": tBool,
		}, "date", "startMin", "endMin"),
		pl.CreateBlock, undoDelete(pl.DeleteBlock))
	addUpdate(reg, "planner_update_block", "planner",
		"Update a planner time block. Send id plus only the fields to change. Times are minutes from midnight and cannot overlap other blocks.",
		s(map[string]string{
			"id": tInteger, "date": tString, "startMin": tInteger, "endMin": tInteger, "title": tString,
			"notesMd": tString, "kind": tString, "color": tString, "taskId": tInteger, "done": tBool,
		}, "id"),
		pl.UpdateBlock, pl.GetBlock)
	addDelete(reg, "planner_delete_block", "planner",
		"Delete a daily planner time block. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		pl.DeleteBlock, pl.GetBlock,
		func(in planner.BlockInput) (planner.Block, error) {
			in.ID = 0
			return pl.CreateBlock(in)
		})
	reg.MustRegister(ai.Tool{
		Name: "planner_set_done", Module: "planner", Kind: ai.KindWrite,
		Description: "Mark a planner time block complete or reopen it. Completing syncs with the linked task when present.",
		InputSchema: s(map[string]string{"id": tInteger, "done": tBool}, "id", "done"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID   int64 `json:"id"`
				Done bool  `json:"done"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return pl.SetDone(in.ID, in.Done)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev planner.Block
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the previous block")
			}
			_, err := pl.SetDone(prev.ID, prev.Done)
			return err
		},
	})
}
