package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	automationSchedulerInterval = 30 * time.Second
	automationRunTimeout        = 2 * time.Minute
	automationMaxSteps          = 12
	maxAutomationOutputRunes    = 100000
)

// StartAutomationScheduler starts the in-process scheduler ticker. It scans
// every 30 seconds and fires enabled automations whose local slot is due. The
// first scan runs on the first tick so app-level hooks wired after module start
// (events, notifications, journal drafts) are ready before anything fires.
func (s *Service) StartAutomationScheduler() {
	s.autoSchedMu.Lock()
	defer s.autoSchedMu.Unlock()
	if s.autoSchedCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.autoSchedCancel = cancel
	s.autoSchedDone = done
	go func() {
		defer close(done)
		ticker := time.NewTicker(automationSchedulerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				_, _ = s.CheckAutomationSchedulesAt(ctx, now)
			}
		}
	}()
}

// StopAutomationScheduler stops the ticker and cancels any active automation
// runs (scheduled or manual), waiting briefly for the scheduler loop and active
// runs to record their final status before returning.
func (s *Service) StopAutomationScheduler() {
	s.autoSchedMu.Lock()
	cancel := s.autoSchedCancel
	done := s.autoSchedDone
	s.autoSchedCancel = nil
	s.autoSchedDone = nil
	s.autoSchedMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.cancelActiveAutomationRuns()
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
	s.waitActiveAutomationRuns(5 * time.Second)
}

// StopAutomationRuns cancels all active automation runs and waits briefly for
// them to finish recording their final status. It is used before clearing AI
// automation data so a run cannot deliver or write after the clear.
func (s *Service) StopAutomationRuns() {
	s.cancelActiveAutomationRuns()
	s.waitActiveAutomationRuns(5 * time.Second)
}

func (s *Service) cancelActiveAutomationRuns() {
	s.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.autoRuns))
	for _, r := range s.autoRuns {
		cancels = append(cancels, r.cancel)
	}
	s.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (s *Service) waitActiveAutomationRuns(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		s.mu.Lock()
		n := len(s.autoRuns)
		s.mu.Unlock()
		if n == 0 || time.Now().After(deadline) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// claimDueAutomations atomically claims the current slot of every enabled,
// due automation before running it, so overlapping scans never duplicate a run.
func (s *Service) claimDueAutomations(now time.Time) ([]Automation, error) {
	enabled, err := s.listEnabledAutomations()
	if err != nil {
		return nil, err
	}
	claimed := []Automation{}
	for _, a := range enabled {
		if !AutomationIsDue(a, now) {
			continue
		}
		slot := AutomationSlot(a, now)
		res, err := s.db.DB().Exec(
			`UPDATE ai_automations SET last_slot = ?, updated_at = ? WHERE id = ? AND enabled = 1 AND last_slot != ?`,
			slot, nowRFC(), a.ID, slot,
		)
		if err != nil {
			return claimed, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			continue
		}
		a.LastSlot = slot
		claimed = append(claimed, a)
	}
	return claimed, nil
}

func (s *Service) releaseAutomationClaims(rows []Automation) {
	for _, a := range rows {
		_, _ = s.db.DB().Exec(`UPDATE ai_automations SET last_slot = '' WHERE id = ? AND last_slot = ?`, a.ID, a.LastSlot)
	}
}

// CheckAutomationSchedulesAt claims every due automation for the given local
// time and runs them sequentially with the schedule trigger. It is the
// deterministic entry point used by the ticker and tests. Results for runs
// that produced a run row are returned (execution errors are recorded on the
// run, not returned as a scan error).
func (s *Service) CheckAutomationSchedulesAt(ctx context.Context, now time.Time) ([]AutomationResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if now.IsZero() {
		now = time.Now()
	}
	claimed, err := s.claimDueAutomations(now)
	if err != nil {
		// Do not leave earlier automations claimed by a scan that failed partway.
		s.releaseAutomationClaims(claimed)
		return nil, err
	}
	results := make([]AutomationResult, 0, len(claimed))
	for i, a := range claimed {
		if ctx.Err() != nil {
			s.releaseAutomationClaims(claimed[i:])
			break
		}
		res, _ := s.RunAutomation(ctx, a.ID, "schedule")
		if res.Run.ID > 0 {
			results = append(results, res)
		} else {
			// The run did not start (for example the automation is already
			// running manually). Release the claim so a later tick retries.
			s.releaseAutomationClaims([]Automation{a})
		}
	}
	return results, nil
}

// RunDueAutomations is a convenience wrapper around
// CheckAutomationSchedulesAt with a background context.
func (s *Service) RunDueAutomations(now time.Time) ([]AutomationResult, error) {
	return s.CheckAutomationSchedulesAt(context.Background(), now)
}

func normalizeAutomationTrigger(trigger string) string {
	if strings.EqualFold(strings.TrimSpace(trigger), "schedule") {
		return "schedule"
	}
	return "manual"
}

func automationContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("automation run timed out")
	}
	return errors.New("automation run was cancelled")
}

func (s *Service) automationProviderModel(auto Automation) (Provider, string, error) {
	var (
		prov Provider
		err  error
	)
	if auto.ProviderID > 0 {
		prov, err = s.GetProvider(auto.ProviderID)
		if err != nil {
			return Provider{}, "", errors.New("the selected provider for this automation was not found")
		}
		if !prov.Enabled {
			return Provider{}, "", errors.New("the selected provider for this automation is disabled")
		}
	} else {
		prov, err = s.defaultProvider()
		if err != nil {
			return Provider{}, "", err
		}
	}
	model := strings.TrimSpace(auto.Model)
	if model == "" {
		model = strings.TrimSpace(prov.DefaultModel)
	}
	if model == "" {
		return Provider{}, "", errors.New("no model is selected for this automation")
	}
	return prov, model, nil
}

// RunAutomation runs one automation headlessly and records a run row. The run
// row is always finished as ok or error, including on provider errors, context
// cancellation and panics. The returned error is non-nil only when the run
// itself did not finish ok (or the run row could not be created/updated);
// provider/engine errors are also stored on the run.
func (s *Service) RunAutomation(ctx context.Context, id int64, trigger string) (AutomationResult, error) {
	auto, err := s.GetAutomation(id)
	if err != nil {
		return AutomationResult{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	trigger = normalizeAutomationTrigger(trigger)

	s.mu.Lock()
	if s.autoBusy[auto.ID] {
		s.mu.Unlock()
		return AutomationResult{}, errors.New("this automation is already running")
	}
	s.autoBusy[auto.ID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.autoBusy, auto.ID)
		s.mu.Unlock()
	}()

	started := time.Now()
	run := AutomationRun{
		AutomationID:   auto.ID,
		AutomationName: auto.Name,
		Trigger:        trigger,
		Status:         "running",
		RunDate:        started.Format(automationDateLayout),
		StartedAt:      started.UTC().Format(time.RFC3339),
	}
	runID, err := s.insertAutomationRun(run)
	if err != nil {
		return AutomationResult{}, err
	}
	run.ID = runID

	runCtx, cancel := context.WithTimeout(ctx, automationRunTimeout)
	s.mu.Lock()
	s.autoRuns[runID] = activeAutomationRun{automationID: auto.ID, cancel: cancel}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.autoRuns, runID)
		s.mu.Unlock()
		cancel()
	}()

	output := ""
	toolCalls := 0
	var runErr error
	prov, model, resolveErr := s.automationProviderModel(auto)
	if resolveErr != nil {
		runErr = resolveErr
	} else {
		key := s.providerKey(prov)
		output, toolCalls, runErr = s.executeAutomationRun(runCtx, auto, prov, model, key)
	}
	output = truncateRunes(strings.TrimSpace(output), maxAutomationOutputRunes)
	// A parent-context cancellation (app stop, clear data, delete) is recorded
	// on the run row but must not add a journal draft or user-facing delivery.
	cancelled := runErr != nil && errors.Is(runCtx.Err(), context.Canceled)

	status := "ok"
	errMsg := ""
	if runErr != nil {
		status = "error"
		errMsg = runErr.Error()
	}
	existsBefore := s.automationRunExists(runID)
	if existsBefore && status == "ok" && auto.DeliverJournal {
		if hook := s.automationJournalHook(); hook != nil {
			if jerr := hook(run.RunDate, auto.Name, output); jerr != nil {
				warn := "journal draft was not saved: " + jerr.Error()
				if errMsg == "" {
					errMsg = warn
				} else {
					errMsg += "; " + warn
				}
			}
		}
	}
	finishedAt := time.Now().UTC().Format(time.RFC3339)
	updated, updateErr := s.finishAutomationRun(runID, status, output, errMsg, toolCalls, finishedAt, cancelled)
	if updateErr != nil && runErr == nil {
		runErr = updateErr
	}

	run.Status = status
	run.OutputMD = output
	run.Error = errMsg
	run.ToolCalls = toolCalls
	run.FinishedAt = finishedAt
	run.Acknowledged = cancelled
	result := AutomationResult{
		Run:            run,
		AutomationID:   auto.ID,
		AutomationName: auto.Name,
		// Cancelled or deleted runs are recorded in history only: do not
		// notify, show on Today or save a journal draft.
		DeliverNotification: auto.DeliverNotification && !cancelled && existsBefore,
		DeliverToday:        auto.DeliverToday && !cancelled && existsBefore,
		DeliverJournal:      auto.DeliverJournal && !cancelled && existsBefore,
		Acknowledged:        cancelled,
	}
	if !cancelled && existsBefore && updated > 0 {
		s.emitEvent("automation:result", result)
		if hook := s.automationResultHook(); hook != nil {
			hook(result)
		}
	}
	if runErr != nil {
		return result, runErr
	}
	return result, nil
}

func (s *Service) automationSystemPrompt(auto Automation, prov Provider, model string, now time.Time) string {
	var b strings.Builder
	b.WriteString("You are Persona, the assistant inside a local-first personal management app, running a scheduled automation.\n")
	fmt.Fprintf(&b, "Automation: %s (#%d).\n", auto.Name, auto.ID)
	fmt.Fprintf(&b, "Current local date and time: %s (%s). Timezone: %s.\n",
		now.Format("2006-01-02 15:04"), now.Weekday().String(), s.setting("timezone", time.Local.String()))
	fmt.Fprintf(&b, "Provider: %s. Model: %s.\n", prov.Name, model)
	if auto.ApprovalPolicy == AutomationPolicyAutoApprove {
		b.WriteString("Approval policy: auto_approve. Read and write tools run without asking for approval. Delete tools are NEVER allowed and will be rejected.\n")
	} else {
		b.WriteString("Approval policy: read_only. Only read tools are available. Write and delete tools are not allowed and will be rejected.\n")
	}
	b.WriteString("Use the provided tools to fetch real data instead of guessing. Never invent record ids. If a tool returns an error, explain it briefly and continue when possible.\n")
	b.WriteString("Finish with a concise, self-contained Markdown answer that is useful on its own when read later on Today, in a notification or in a journal draft. Do not mention internal tool plumbing.\n")
	if name := s.setting("profile_name", ""); name != "" {
		fmt.Fprintf(&b, "User name: %s.\n", name)
	}
	b.WriteString(s.memoryPrompt())
	return b.String()
}

func (s *Service) automationTools(auto Automation) []chatTool {
	tools := s.registry.List()
	out := make([]chatTool, 0, len(tools))
	for _, t := range tools {
		if auto.ApprovalPolicy != AutomationPolicyAutoApprove && t.Kind != KindRead {
			continue
		}
		out = append(out, chatTool{
			Type: "function",
			Function: chatToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return out
}

// handleAutomationToolCall runs or rejects one tool call made by the model.
// Reads always run; writes run only under auto_approve; deletes never run.
// Every attempted non-read call is audited with actor "automation".
func (s *Service) handleAutomationToolCall(ctx context.Context, auto Automation, call toolCall) string {
	name := call.Function.Name
	args := json.RawMessage(strings.TrimSpace(call.Function.Arguments))
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	tool, found := s.registry.Get(name)
	if !found {
		return resultError(fmt.Sprintf("unknown tool %q", name))
	}

	var before json.RawMessage
	if tool.Kind != KindRead && tool.Snapshot != nil {
		if snap, err := tool.Snapshot(ctx, args); err == nil {
			before = snap
		}
	}

	deny := ""
	switch tool.Kind {
	case KindRead:
		// reads always allowed
	case KindDelete:
		deny = "delete tools are not allowed in automations"
	case KindWrite:
		if auto.ApprovalPolicy != AutomationPolicyAutoApprove {
			deny = "this automation is read-only; write tools are not allowed"
		}
	default:
		deny = "this tool kind is not allowed in automations"
	}
	if deny != "" {
		_, _ = s.recordAudit(AuditEntry{
			Actor: "automation", SessionID: 0, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
			EntityID: extractEntityID(args), ArgsJSON: string(args), BeforeJSON: string(before),
			Status: "rejected", Error: deny,
		})
		return resultError(deny)
	}

	res, err := tool.Handler(ctx, args)
	if err != nil {
		_, _ = s.recordAudit(AuditEntry{
			Actor: "automation", SessionID: 0, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
			EntityID: extractEntityID(args), ArgsJSON: string(args), BeforeJSON: string(before),
			Status: "error", Error: err.Error(),
		})
		return resultError(err.Error())
	}
	resultText, after := resultOK(res)
	entityID := extractEntityID(after)
	if entityID == 0 {
		entityID = extractEntityID(args)
	}
	_, _ = s.recordAudit(AuditEntry{
		Actor: "automation", SessionID: 0, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
		EntityID: entityID, ArgsJSON: string(args), BeforeJSON: string(before), AfterJSON: string(after), Status: "ok",
	})
	if tool.Kind == KindWrite {
		s.notifyChanged(tool.Module, "automation_updated", entityID)
	}
	return resultText
}

func (s *Service) executeAutomationRun(ctx context.Context, auto Automation, prov Provider, model, key string) (output string, toolCalls int, err error) {
	defer func() {
		if r := recover(); r != nil {
			output = ""
			err = fmt.Errorf("automation run failed unexpectedly: %v", r)
		}
	}()

	steps := s.maxSteps()
	if steps > automationMaxSteps {
		steps = automationMaxSteps
	}
	if steps < 1 {
		steps = 1
	}
	tools := s.automationTools(auto)
	messages := []requestMessage{
		{Role: "system", Content: s.automationSystemPrompt(auto, prov, model, time.Now())},
		{Role: "user", Content: auto.Prompt},
	}
	for step := 0; step < steps; step++ {
		if ctx.Err() != nil {
			return "", toolCalls, automationContextError(ctx)
		}
		req := chatRequest{Model: model, Messages: messages, Tools: tools}
		content, calls, reqErr := streamChat(ctx, prov.BaseURL, key, req, nil)
		if reqErr != nil {
			if ctx.Err() != nil {
				return "", toolCalls, automationContextError(ctx)
			}
			return "", toolCalls, reqErr
		}
		if len(calls) == 0 {
			return strings.TrimSpace(content), toolCalls, nil
		}
		messages = append(messages, requestMessage{Role: "assistant", Content: content, ToolCalls: calls})
		for _, call := range calls {
			if ctx.Err() != nil {
				return "", toolCalls, automationContextError(ctx)
			}
			toolCalls++
			resultJSON := s.handleAutomationToolCall(ctx, auto, call)
			messages = append(messages, requestMessage{Role: "tool", ToolCallID: call.ID, Content: resultJSON})
		}
	}
	return "", toolCalls, fmt.Errorf("automation reached the %d-step tool safety limit without a final answer", steps)
}
