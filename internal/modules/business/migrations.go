package business

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "business: clients, deals, products, invoices, money, time",
		SQL: `
CREATE TABLE IF NOT EXISTS clients (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	company TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	website TEXT NOT NULL DEFAULT '',
	address TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'person',
	status TEXT NOT NULL DEFAULT 'lead',
	notes_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS deal_stages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	position INTEGER NOT NULL DEFAULT 0,
	is_won INTEGER NOT NULL DEFAULT 0,
	is_lost INTEGER NOT NULL DEFAULT 0
);

INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Lead', 0, 0, 0
WHERE NOT EXISTS (SELECT 1 FROM deal_stages);
INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Contacted', 1, 0, 0
WHERE NOT EXISTS (SELECT 1 FROM deal_stages WHERE name = 'Contacted');
INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Proposal', 2, 0, 0
WHERE NOT EXISTS (SELECT 1 FROM deal_stages WHERE name = 'Proposal');
INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Negotiation', 3, 0, 0
WHERE NOT EXISTS (SELECT 1 FROM deal_stages WHERE name = 'Negotiation');
INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Won', 4, 1, 0
WHERE NOT EXISTS (SELECT 1 FROM deal_stages WHERE name = 'Won');
INSERT INTO deal_stages(name, position, is_won, is_lost)
SELECT 'Lost', 5, 0, 1
WHERE NOT EXISTS (SELECT 1 FROM deal_stages WHERE name = 'Lost');

CREATE TABLE IF NOT EXISTS deals (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL,
	stage_id INTEGER NOT NULL REFERENCES deal_stages(id) ON DELETE RESTRICT,
	value REAL NOT NULL DEFAULT 0,
	probability INTEGER NOT NULL DEFAULT 0,
	expected_close_date TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_deals_stage_pos ON deals(stage_id, position);
CREATE INDEX IF NOT EXISTS idx_deals_client ON deals(client_id);

CREATE TABLE IF NOT EXISTS products (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	price REAL NOT NULL DEFAULT 0,
	unit TEXT NOT NULL DEFAULT 'unit',
	active INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS invoices (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	number TEXT NOT NULL UNIQUE,
	client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL,
	issue_date TEXT NOT NULL,
	due_date TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'draft',
	tax_pct REAL NOT NULL DEFAULT 0,
	discount REAL NOT NULL DEFAULT 0,
	notes_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_invoices_client ON invoices(client_id);
CREATE INDEX IF NOT EXISTS idx_invoices_status ON invoices(status);

CREATE TABLE IF NOT EXISTS invoice_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
	description TEXT NOT NULL,
	quantity REAL NOT NULL DEFAULT 1,
	unit_price REAL NOT NULL DEFAULT 0,
	product_id INTEGER NOT NULL DEFAULT 0,
	position INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice ON invoice_items(invoice_id);

CREATE TABLE IF NOT EXISTS payments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
	date TEXT NOT NULL,
	amount REAL NOT NULL,
	method TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_payments_invoice ON payments(invoice_id);

CREATE TABLE IF NOT EXISTS money_categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	color TEXT NOT NULL DEFAULT '#a35f05'
);

CREATE TABLE IF NOT EXISTS money_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('income', 'expense')),
	amount REAL NOT NULL,
	category_id INTEGER REFERENCES money_categories(id) ON DELETE SET NULL,
	client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL,
	project_id INTEGER NOT NULL DEFAULT 0,
	account_label TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	receipt_id INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_money_entries_date ON money_entries(date);
CREATE INDEX IF NOT EXISTS idx_money_entries_kind ON money_entries(kind);

CREATE TABLE IF NOT EXISTS time_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id INTEGER NOT NULL DEFAULT 0,
	task_id INTEGER NOT NULL DEFAULT 0,
	client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL,
	description TEXT NOT NULL DEFAULT '',
	start_at TEXT NOT NULL,
	end_at TEXT NOT NULL DEFAULT '',
	duration_minutes INTEGER NOT NULL DEFAULT 0,
	billable INTEGER NOT NULL DEFAULT 0,
	hourly_rate REAL NOT NULL DEFAULT 0,
	invoiced INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_time_entries_start ON time_entries(start_at);
CREATE INDEX IF NOT EXISTS idx_time_entries_project ON time_entries(project_id);
`,
	},
	{
		Version: 2,
		Name:    "business: recurring invoices",
		SQL: `
ALTER TABLE invoices ADD COLUMN recurrence TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN recurrence_next TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN recurrence_end TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN recurrence_parent_id INTEGER;
CREATE INDEX IF NOT EXISTS idx_invoices_recurrence_next ON invoices(recurrence_next);
`,
	},
	{
		Version: 3,
		Name:    "business: analytics indexes for money and time ranges",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_money_entries_date_kind_amount ON money_entries(date, kind, amount);
CREATE INDEX IF NOT EXISTS idx_time_entries_range ON time_entries(end_at, start_at, project_id);
CREATE INDEX IF NOT EXISTS idx_payments_date ON payments(date);
`,
	},
	{
		Version: 4,
		Name:    "business: budgets and recurring money",
		SQL: `
CREATE TABLE IF NOT EXISTS budgets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL DEFAULT '',
	category_id INTEGER REFERENCES money_categories(id) ON DELETE SET NULL,
	period TEXT NOT NULL DEFAULT 'monthly' CHECK (period IN ('monthly', 'weekly', 'yearly')),
	amount REAL NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_budgets_category ON budgets(category_id);
CREATE INDEX IF NOT EXISTS idx_budgets_category_period ON budgets(category_id, period);

CREATE TABLE IF NOT EXISTS recurring_money_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('income', 'expense')),
	amount REAL NOT NULL,
	category_id INTEGER REFERENCES money_categories(id) ON DELETE SET NULL,
	client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL,
	account_label TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	frequency TEXT NOT NULL DEFAULT 'monthly' CHECK (frequency IN ('weekly', 'monthly', 'quarterly', 'yearly')),
	next_date TEXT NOT NULL,
	end_date TEXT NOT NULL DEFAULT '',
	auto_post INTEGER NOT NULL DEFAULT 1,
	is_subscription INTEGER NOT NULL DEFAULT 0,
	reminder_days INTEGER NOT NULL DEFAULT 3,
	active INTEGER NOT NULL DEFAULT 1,
	last_posted_date TEXT NOT NULL DEFAULT '',
	reminder_fired_for TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_recurring_money_rules_active_next ON recurring_money_rules(active, next_date);
CREATE INDEX IF NOT EXISTS idx_recurring_money_rules_active_auto_next ON recurring_money_rules(active, auto_post, next_date);
CREATE INDEX IF NOT EXISTS idx_recurring_money_rules_active_sub ON recurring_money_rules(active, is_subscription);

ALTER TABLE money_entries ADD COLUMN recurring_rule_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_money_entries_recurring_rule ON money_entries(recurring_rule_id);
CREATE INDEX IF NOT EXISTS idx_money_entries_kind_date_category ON money_entries(kind, date, category_id, amount);
`,
	},
	{
		Version: 5,
		Name:    "business: budget rollover, thresholds, alerts and subscription price history",
		SQL: `
ALTER TABLE budgets ADD COLUMN rollover INTEGER NOT NULL DEFAULT 0;
ALTER TABLE budgets ADD COLUMN warning_pct INTEGER NOT NULL DEFAULT 80;
ALTER TABLE budgets ADD COLUMN alert_fired_period TEXT NOT NULL DEFAULT '';
ALTER TABLE budgets ADD COLUMN alert_fired_status TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS subscription_price_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id INTEGER NOT NULL REFERENCES recurring_money_rules(id) ON DELETE CASCADE,
	rule_name TEXT NOT NULL DEFAULT '',
	old_amount REAL NOT NULL DEFAULT 0,
	new_amount REAL NOT NULL,
	old_frequency TEXT NOT NULL DEFAULT '',
	new_frequency TEXT NOT NULL DEFAULT '',
	changed_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_subscription_price_history_rule ON subscription_price_history(rule_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_subscription_price_history_changed ON subscription_price_history(changed_at);
`,
	},
}
