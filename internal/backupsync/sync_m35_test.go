package backupsync

import (
	"testing"
	"time"
)

func TestSyncRoundtripBudgetsRecurringAndAutomations(t *testing.T) {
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

	ts := "2026-06-01T00:00:00Z"
	catID := a.exec(`INSERT INTO money_categories(name, color) VALUES('Bills', '#2856b8')`)
	clientID := a.exec(`INSERT INTO clients(name, company, email, phone, website, address, kind, status, notes_md, created_at, updated_at)
		VALUES('Acme', '', '', '', '', '', 'company', 'active', '', ?, ?)`, ts, ts)
	budgetCat := a.exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at)
		VALUES('Bills budget', ?, 'monthly', 500, 1, ?, ?)`, catID, ts, ts)
	if budgetCat <= 0 {
		t.Fatal("budget insert failed")
	}
	a.exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at)
		VALUES('Overall budget', NULL, 'yearly', 5000, 1, ?, ?)`, ts, ts)
	ruleID := a.exec(`INSERT INTO recurring_money_rules(name, kind, amount, category_id, client_id, account_label, notes_md,
		frequency, next_date, end_date, auto_post, is_subscription, reminder_days, active, last_posted_date,
		reminder_fired_for, created_at, updated_at)
		VALUES('Rent', 'expense', 1200, ?, ?, 'Bank', 'Monthly rent', 'monthly', '2026-07-01', '', 1, 0, 3, 1, '',
		'2026-06-01', ?, ?)`, catID, clientID, ts, ts)
	a.exec(`INSERT INTO money_entries(date, kind, amount, category_id, client_id, project_id, account_label, notes_md,
		recurring_rule_id, receipt_id, created_at, updated_at)
		VALUES('2026-06-01', 'expense', 1200, ?, ?, 0, 'Bank', 'posted', ?, 0, ?, ?)`, catID, clientID, ruleID, ts, ts)
	provID := a.exec(`INSERT INTO ai_providers(name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at)
		VALUES('OpenAI', 'https://api.openai.com/v1', 'keychain:A', 'gpt', 1, 0, ?, ?)`, ts, ts)
	autoID := a.exec(`INSERT INTO ai_automations(name, prompt, schedule_kind, time_of_day, weekday, day_of_month,
		provider_id, model, approval_policy, deliver_notification, deliver_today, deliver_journal, enabled, last_slot,
		created_at, updated_at)
		VALUES('Morning brief', 'Summarize today', 'weekdays', '08:00', 0, 1, ?, 'gpt', 'read_only', 1, 1, 0, 1, '',
		?, ?)`, provID, ts, ts)
	a.exec(`INSERT INTO ai_automation_runs(automation_id, automation_name, trigger, status, output_md, error, tool_calls,
		run_date, started_at, finished_at, acknowledged)
		VALUES(?, 'Morning brief', 'schedule', 'ok', 'Brief output', '', 0, '2026-06-01', ?, ?, 0)`, autoID, ts, ts)
	a.sync()
	b.sync()

	if got := b.count(`SELECT COUNT(*) FROM budgets`); got != 2 {
		t.Fatalf("budgets synced = %d, want 2", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM budgets b JOIN money_categories c ON c.id = b.category_id
		WHERE b.name = 'Bills budget' AND c.name = 'Bills' AND b.amount = 500 AND b.period = 'monthly' AND b.enabled = 1`); got != 1 {
		t.Fatalf("category budget ref/value not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM budgets WHERE name = 'Overall budget' AND category_id IS NULL AND period = 'yearly'`); got != 1 {
		t.Fatalf("overall NULL category budget not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM recurring_money_rules r
		JOIN money_categories c ON c.id = r.category_id
		JOIN clients cl ON cl.id = r.client_id
		WHERE r.name = 'Rent' AND c.name = 'Bills' AND cl.name = 'Acme' AND r.reminder_fired_for = ''`); got != 1 {
		t.Fatalf("recurring rule refs/defaults not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM money_entries m JOIN recurring_money_rules r ON r.id = m.recurring_rule_id
		WHERE m.notes_md = 'posted' AND r.name = 'Rent'`); got != 1 {
		t.Fatalf("money_entries.recurring_rule_id ref not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM ai_automations a JOIN ai_providers p ON p.id = a.provider_id
		WHERE a.name = 'Morning brief' AND p.name = 'OpenAI' AND a.last_slot = ''`); got != 1 {
		t.Fatalf("automation/provider ref not synced: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM ai_automation_runs r JOIN ai_automations a ON a.id = r.automation_id
		WHERE a.name = 'Morning brief' AND r.output_md = 'Brief output' AND r.status = 'ok'`); got != 1 {
		t.Fatalf("automation run not synced: %d", got)
	}

	// reminder_fired_for is device-local: it must not upload from A and must
	// survive remote updates on B.
	b.exec(`UPDATE recurring_money_rules SET reminder_fired_for = '2026-07-01' WHERE name = 'Rent'`)
	a.now = base.Add(time.Minute)
	a.exec(`UPDATE recurring_money_rules SET name = 'Rent Updated', updated_at = ? WHERE name = 'Rent'`, "2026-06-01T12:01:00Z")
	a.sync()
	b.now = base.Add(2 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM recurring_money_rules WHERE name = 'Rent Updated' AND reminder_fired_for = '2026-07-01'`); got != 1 {
		t.Fatalf("local reminder_fired_for overwritten or update not synced: %d", got)
	}

	// Derived search tables and engineering-only local state are not synced.
	if specFor("search_docs") != nil || specFor("search_fts") != nil {
		t.Fatal("derived search tables must not have sync specs")
	}
	for _, table := range tableOrder {
		if table == "search_docs" || table == "search_fts" {
			t.Fatalf("derived search table %q is in tableOrder", table)
		}
	}
	if spec := specFor("recurring_money_rules"); spec == nil || !spec.LocalOnlySet()["reminder_fired_for"] {
		t.Fatal("recurring_money_rules.fired marker must stay local-only")
	}
	if spec := specFor("budgets"); spec == nil || !spec.RefMap()["category_id"].Nullable {
		t.Fatal("budgets.category_id ref must be nullable")
	}
	if spec := specFor("money_entries"); spec == nil || spec.RefMap()["recurring_rule_id"].Table != "recurring_money_rules" {
		t.Fatal("money_entries.recurring_rule_id ref missing")
	}
}
