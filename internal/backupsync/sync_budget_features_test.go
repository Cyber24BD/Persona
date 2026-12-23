package backupsync

import (
	"testing"
	"time"
)

func TestSyncBudgetRolloverThresholdAndPriceHistory(t *testing.T) {
	remote := newFakeRemote()
	a := newTestDevice(t, remote)
	b := newTestDevice(t, remote)
	base := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	a.now = base
	b.now = base
	a.configure(remote)
	b.configure(remote)
	a.useKey(testKey)
	b.useKey(testKey)

	ts := "2026-07-01T00:00:00Z"
	a.exec(`INSERT INTO budgets(name, category_id, period, amount, rollover, warning_pct, alert_fired_period,
		alert_fired_status, enabled, created_at, updated_at)
		VALUES('Rollover budget', NULL, 'monthly', 500, 1, 65, '2026-07-01|2026-07-31', 'warning', 1, ?, ?)`, ts, ts)
	ruleID := a.exec(`INSERT INTO recurring_money_rules(name, kind, amount, frequency, next_date, auto_post,
		is_subscription, reminder_days, active, last_posted_date, reminder_fired_for, created_at, updated_at)
		VALUES('Streaming', 'expense', 25, 'monthly', '2026-08-01', 1, 1, 3, 1, '', '', ?, ?)`, ts, ts)
	a.exec(`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		VALUES(?, 'Streaming', 0, 10, '', 'monthly', ?)`, ruleID, ts)
	a.exec(`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		VALUES(?, 'Streaming', 10, 25, 'monthly', 'monthly', ?)`, ruleID, ts)
	a.sync()
	b.sync()

	if got := b.count(`SELECT COUNT(*) FROM budgets WHERE name = 'Rollover budget' AND rollover = 1
		AND warning_pct = 65 AND alert_fired_period = '' AND alert_fired_status = ''`); got != 1 {
		t.Fatalf("rollover/warning synced or local alert markers not cleared: %d", got)
	}
	if got := b.count(`SELECT COUNT(*) FROM subscription_price_history h JOIN recurring_money_rules r ON r.id = h.rule_id
		WHERE r.name = 'Streaming' AND h.new_amount = 25 AND h.old_amount = 10`); got != 1 {
		t.Fatalf("price history synced = %d, want 1", got)
	}
	if spec := specFor("budgets"); spec == nil || !spec.LocalOnlySet()["alert_fired_period"] || !spec.LocalOnlySet()["alert_fired_status"] {
		t.Fatal("budget alert markers must be local-only")
	}
	// Local alert markers must survive remote updates on this device.
	b.exec(`UPDATE budgets SET alert_fired_period = '2026-08-01|2026-08-31', alert_fired_status = 'over' WHERE name = 'Rollover budget'`)
	a.now = base.Add(time.Minute)
	a.exec(`UPDATE budgets SET name = 'Rollover budget 2', updated_at = ? WHERE name = 'Rollover budget'`, "2026-07-01T12:01:00Z")
	a.sync()
	b.now = base.Add(2 * time.Minute)
	b.sync()
	if got := b.count(`SELECT COUNT(*) FROM budgets WHERE name = 'Rollover budget 2'
		AND alert_fired_period = '2026-08-01|2026-08-31' AND alert_fired_status = 'over'`); got != 1 {
		t.Fatalf("local budget alert markers overwritten or update not synced: %d", got)
	}
}
