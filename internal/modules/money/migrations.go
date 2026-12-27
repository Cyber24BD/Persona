package money

import "persona/internal/store"

// migrations are owned by the money module. Every table is prefixed with
// finance_ so it never collides with the business module's money_* tables.
var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "money: personal finance workspace",
		SQL: `
CREATE TABLE IF NOT EXISTS finance_currencies (
	code TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	symbol TEXT NOT NULL DEFAULT '',
	decimals INTEGER NOT NULL DEFAULT 2,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS finance_rates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	base_code TEXT NOT NULL REFERENCES finance_currencies(code) ON DELETE CASCADE,
	quote_code TEXT NOT NULL REFERENCES finance_currencies(code) ON DELETE CASCADE,
	rate REAL NOT NULL CHECK (rate > 0),
	source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'auto')),
	fetched_at TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	UNIQUE(base_code, quote_code)
);
CREATE INDEX IF NOT EXISTS idx_finance_rates_quote ON finance_rates(quote_code, source);

CREATE TABLE IF NOT EXISTS finance_wallets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'cash',
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	opening_balance REAL NOT NULL DEFAULT 0,
	institution TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#4f46e5',
	icon TEXT NOT NULL DEFAULT '',
	include_in_total INTEGER NOT NULL DEFAULT 1,
	archived INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_wallets_active ON finance_wallets(archived, sort_order, id);
CREATE INDEX IF NOT EXISTS idx_finance_wallets_currency ON finance_wallets(currency);

CREATE TABLE IF NOT EXISTS finance_categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('income', 'expense', 'both')),
	parent_id INTEGER REFERENCES finance_categories(id) ON DELETE CASCADE,
	color TEXT NOT NULL DEFAULT '#64748b',
	icon TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	archived INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_categories_parent ON finance_categories(parent_id, sort_order, name);

CREATE TABLE IF NOT EXISTS finance_budgets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	amount REAL NOT NULL CHECK (amount > 0),
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	kind TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('expense', 'income')),
	category_id INTEGER REFERENCES finance_categories(id) ON DELETE SET NULL,
	include_children INTEGER NOT NULL DEFAULT 1,
	wallet_id INTEGER REFERENCES finance_wallets(id) ON DELETE SET NULL,
	period TEXT NOT NULL DEFAULT 'monthly' CHECK (period IN ('once', 'daily', 'weekly', 'monthly', 'yearly', 'custom')),
	period_days INTEGER NOT NULL DEFAULT 30,
	start_date TEXT NOT NULL,
	end_date TEXT NOT NULL DEFAULT '',
	start_time TEXT NOT NULL DEFAULT '',
	end_time TEXT NOT NULL DEFAULT '',
	rollover INTEGER NOT NULL DEFAULT 0,
	warning_pct INTEGER NOT NULL DEFAULT 80,
	auto_show INTEGER NOT NULL DEFAULT 1,
	color TEXT NOT NULL DEFAULT '#4f46e5',
	icon TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	show_fired_key TEXT NOT NULL DEFAULT '',
	alert_fired_key TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_budgets_enabled ON finance_budgets(enabled, auto_show, start_date);
CREATE INDEX IF NOT EXISTS idx_finance_budgets_category ON finance_budgets(category_id);
CREATE INDEX IF NOT EXISTS idx_finance_budgets_wallet ON finance_budgets(wallet_id);

CREATE TABLE IF NOT EXISTS finance_transactions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL CHECK (kind IN ('income', 'expense')),
	date TEXT NOT NULL,
	amount REAL NOT NULL CHECK (amount > 0),
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	base_amount REAL NOT NULL DEFAULT 0,
	base_rate REAL NOT NULL DEFAULT 1,
	wallet_id INTEGER NOT NULL REFERENCES finance_wallets(id) ON DELETE CASCADE,
	category_id INTEGER REFERENCES finance_categories(id) ON DELETE SET NULL,
	budget_id INTEGER REFERENCES finance_budgets(id) ON DELETE SET NULL,
	merchant TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	import_hash TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_tx_date_id ON finance_transactions(date DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_finance_tx_wallet_date ON finance_transactions(wallet_id, date);
CREATE INDEX IF NOT EXISTS idx_finance_tx_category_date ON finance_transactions(category_id, date);
CREATE INDEX IF NOT EXISTS idx_finance_tx_kind_date ON finance_transactions(kind, date, base_amount);
CREATE INDEX IF NOT EXISTS idx_finance_tx_budget_date ON finance_transactions(budget_id, date);
CREATE INDEX IF NOT EXISTS idx_finance_tx_currency_date ON finance_transactions(currency, date);
CREATE INDEX IF NOT EXISTS idx_finance_tx_import_hash ON finance_transactions(import_hash);
CREATE INDEX IF NOT EXISTS idx_finance_tx_date_kind_cat_wallet ON finance_transactions(date, kind, category_id, wallet_id, base_amount);

CREATE TABLE IF NOT EXISTS finance_transfers (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	from_wallet_id INTEGER NOT NULL REFERENCES finance_wallets(id) ON DELETE CASCADE,
	to_wallet_id INTEGER NOT NULL REFERENCES finance_wallets(id) ON DELETE CASCADE,
	from_amount REAL NOT NULL CHECK (from_amount > 0),
	to_amount REAL NOT NULL CHECK (to_amount > 0),
	fee REAL NOT NULL DEFAULT 0,
	from_currency TEXT NOT NULL,
	to_currency TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_transfers_date ON finance_transfers(date DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_finance_transfers_from ON finance_transfers(from_wallet_id, date);
CREATE INDEX IF NOT EXISTS idx_finance_transfers_to ON finance_transfers(to_wallet_id, date);

CREATE TABLE IF NOT EXISTS finance_subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	amount REAL NOT NULL CHECK (amount > 0),
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	cycle TEXT NOT NULL DEFAULT 'monthly' CHECK (cycle IN ('weekly', 'monthly', 'quarterly', 'semiannual', 'yearly', 'custom')),
	interval_count INTEGER NOT NULL DEFAULT 1,
	custom_days INTEGER NOT NULL DEFAULT 0,
	next_billing_date TEXT NOT NULL,
	start_date TEXT NOT NULL DEFAULT '',
	end_date TEXT NOT NULL DEFAULT '',
	cancel_by_date TEXT NOT NULL DEFAULT '',
	reminder_days INTEGER NOT NULL DEFAULT 3,
	auto_renew INTEGER NOT NULL DEFAULT 1,
	auto_post INTEGER NOT NULL DEFAULT 0,
	notify_before_end INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'cancelled', 'ended')),
	wallet_id INTEGER REFERENCES finance_wallets(id) ON DELETE SET NULL,
	category_id INTEGER REFERENCES finance_categories(id) ON DELETE SET NULL,
	url TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#0f7a7a',
	icon TEXT NOT NULL DEFAULT '',
	reminder_fired_for TEXT NOT NULL DEFAULT '',
	cancelled_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_subs_active_next ON finance_subscriptions(status, next_billing_date);
CREATE INDEX IF NOT EXISTS idx_finance_subs_auto_next ON finance_subscriptions(status, auto_post, next_billing_date);
CREATE INDEX IF NOT EXISTS idx_finance_subs_wallet ON finance_subscriptions(wallet_id);
CREATE INDEX IF NOT EXISTS idx_finance_subs_category ON finance_subscriptions(category_id);

CREATE TABLE IF NOT EXISTS finance_subscription_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	subscription_id INTEGER NOT NULL REFERENCES finance_subscriptions(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'updated',
	old_amount REAL NOT NULL DEFAULT 0,
	new_amount REAL NOT NULL DEFAULT 0,
	old_cycle TEXT NOT NULL DEFAULT '',
	new_cycle TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_sub_history_sub ON finance_subscription_history(subscription_id, id DESC);

CREATE TABLE IF NOT EXISTS finance_plan_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('income', 'expense')),
	title TEXT NOT NULL,
	amount REAL NOT NULL CHECK (amount > 0),
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	wallet_id INTEGER REFERENCES finance_wallets(id) ON DELETE SET NULL,
	category_id INTEGER REFERENCES finance_categories(id) ON DELETE SET NULL,
	budget_id INTEGER REFERENCES finance_budgets(id) ON DELETE SET NULL,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'done', 'skipped')),
	posted_transaction_id INTEGER REFERENCES finance_transactions(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_plan_date ON finance_plan_items(date, status, id);
CREATE INDEX IF NOT EXISTS idx_finance_plan_wallet ON finance_plan_items(wallet_id);
CREATE INDEX IF NOT EXISTS idx_finance_plan_posted ON finance_plan_items(posted_transaction_id);

INSERT OR IGNORE INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES
	('USD', 'US Dollar', '$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('EUR', 'Euro', '€', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('GBP', 'British Pound', '£', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('BDT', 'Bangladeshi Taka', '৳', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('INR', 'Indian Rupee', '₹', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('JPY', 'Japanese Yen', '¥', 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('CNY', 'Chinese Yuan', '¥', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('CAD', 'Canadian Dollar', 'C$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('AUD', 'Australian Dollar', 'A$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('CHF', 'Swiss Franc', 'Fr', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('AED', 'UAE Dirham', 'د.إ', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('SAR', 'Saudi Riyal', '﷼', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('QAR', 'Qatari Riyal', 'ر.ق', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('KWD', 'Kuwaiti Dinar', 'د.ك', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('PKR', 'Pakistani Rupee', '₨', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('TRY', 'Turkish Lira', '₺', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('IDR', 'Indonesian Rupiah', 'Rp', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('MYR', 'Malaysian Ringgit', 'RM', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('SGD', 'Singapore Dollar', 'S$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('PHP', 'Philippine Peso', '₱', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('THB', 'Thai Baht', '฿', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('VND', 'Vietnamese Dong', '₫', 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('KRW', 'South Korean Won', '₩', 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('NGN', 'Nigerian Naira', '₦', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('KES', 'Kenyan Shilling', 'KSh', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('ZAR', 'South African Rand', 'R', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('BRL', 'Brazilian Real', 'R$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('MXN', 'Mexican Peso', 'MX$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('RUB', 'Russian Ruble', '₽', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('HKD', 'Hong Kong Dollar', 'HK$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('NZD', 'New Zealand Dollar', 'NZ$', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('SEK', 'Swedish Krona', 'kr', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('NOK', 'Norwegian Krone', 'kr', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('DKK', 'Danish Krone', 'kr', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('PLN', 'Polish Zloty', 'zł', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('EGP', 'Egyptian Pound', 'E£', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('LKR', 'Sri Lankan Rupee', 'Rs', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('NPR', 'Nepalese Rupee', 'Rs', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	('MMK', 'Myanmar Kyat', 'K', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

INSERT OR IGNORE INTO finance_categories(id, name, kind, parent_id, color, sort_order, created_at, updated_at) VALUES
	(1, 'Food & Dining', 'expense', NULL, '#ef7d3b', 10, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(2, 'Transport', 'expense', NULL, '#3b82f6', 20, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(3, 'Housing', 'expense', NULL, '#8b5cf6', 30, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(4, 'Utilities', 'expense', NULL, '#06b6d4', 40, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(5, 'Shopping', 'expense', NULL, '#ec4899', 50, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(6, 'Health', 'expense', NULL, '#10b981', 60, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(7, 'Entertainment', 'expense', NULL, '#f59e0b', 70, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(8, 'Education', 'expense', NULL, '#6366f1', 80, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(9, 'Travel', 'expense', NULL, '#14b8a6', 90, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(10, 'Personal Care', 'expense', NULL, '#e11d48', 100, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(11, 'Gifts & Donations', 'expense', NULL, '#f97316', 110, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(12, 'Bills & Subscriptions', 'expense', NULL, '#64748b', 120, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(13, 'Other Expense', 'expense', NULL, '#94a3b8', 130, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(14, 'Salary', 'income', NULL, '#22c55e', 140, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(15, 'Business', 'income', NULL, '#059669', 150, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(16, 'Freelance', 'income', NULL, '#0d9488', 160, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(17, 'Investments', 'income', NULL, '#84cc16', 170, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(18, 'Other Income', 'income', NULL, '#a3e635', 180, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(101, 'Dining Out', 'expense', 1, '#fb923c', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(102, 'Groceries', 'expense', 1, '#f97316', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(103, 'Coffee & Snacks', 'expense', 1, '#fdba74', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(111, 'Fuel', 'expense', 2, '#60a5fa', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(112, 'Public Transit', 'expense', 2, '#93c5fd', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(113, 'Taxi & Rideshare', 'expense', 2, '#2563eb', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(121, 'Rent', 'expense', 3, '#a78bfa', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(122, 'Mortgage', 'expense', 3, '#7c3aed', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(123, 'Home Maintenance', 'expense', 3, '#c4b5fd', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(131, 'Electricity', 'expense', 4, '#22d3ee', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(132, 'Water', 'expense', 4, '#67e8f9', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(133, 'Internet & Phone', 'expense', 4, '#0e7490', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(141, 'Clothing', 'expense', 5, '#f472b6', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(142, 'Electronics', 'expense', 5, '#db2777', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(143, 'Household', 'expense', 5, '#fbcfe8', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(151, 'Medicine', 'expense', 6, '#34d399', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(152, 'Doctor & Hospital', 'expense', 6, '#059669', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(153, 'Fitness', 'expense', 6, '#6ee7b7', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(161, 'Movies & Games', 'expense', 7, '#fbbf24', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(162, 'Events & Hobbies', 'expense', 7, '#d97706', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(171, 'Courses', 'expense', 8, '#818cf8', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(172, 'Books & Supplies', 'expense', 8, '#4f46e5', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(181, 'Flights', 'expense', 9, '#2dd4bf', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(182, 'Hotels', 'expense', 9, '#0d9488', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(183, 'Local Travel', 'expense', 9, '#99f6e4', 3, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(191, 'Subscriptions', 'expense', 12, '#94a3b8', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(192, 'Insurance', 'expense', 12, '#475569', 2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

INSERT OR IGNORE INTO settings(key, value) VALUES
	('money_base_currency', 'USD'),
	('money_auto_rates', '1'),
	('money_last_rate_sync_at', ''),
	('money_last_rate_sync_status', ''),
	('money_last_rate_sync_error', '');
`,
	},
	{
		Version: 2,
		Name:    "money: recurring income and expense rules",
		SQL: `
CREATE TABLE IF NOT EXISTS finance_recurring_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('income', 'expense')),
	amount REAL NOT NULL CHECK (amount > 0),
	currency TEXT NOT NULL REFERENCES finance_currencies(code),
	wallet_id INTEGER REFERENCES finance_wallets(id) ON DELETE SET NULL,
	category_id INTEGER REFERENCES finance_categories(id) ON DELETE SET NULL,
	budget_id INTEGER REFERENCES finance_budgets(id) ON DELETE SET NULL,
	frequency TEXT NOT NULL DEFAULT 'monthly' CHECK (frequency IN ('daily', 'weekly', 'monthly', 'quarterly', 'semiannual', 'yearly', 'custom')),
	interval_count INTEGER NOT NULL DEFAULT 1,
	custom_days INTEGER NOT NULL DEFAULT 0,
	start_date TEXT NOT NULL,
	next_date TEXT NOT NULL,
	end_date TEXT NOT NULL DEFAULT '',
	auto_post INTEGER NOT NULL DEFAULT 1,
	reminder_days INTEGER NOT NULL DEFAULT 3,
	notify INTEGER NOT NULL DEFAULT 1,
	active INTEGER NOT NULL DEFAULT 1,
	notes TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#4f46e5',
	icon TEXT NOT NULL DEFAULT '',
	reminder_fired_for TEXT NOT NULL DEFAULT '',
	last_posted_date TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_recurring_active_next ON finance_recurring_rules(active, next_date);
CREATE INDEX IF NOT EXISTS idx_finance_recurring_auto_next ON finance_recurring_rules(active, auto_post, next_date);
CREATE INDEX IF NOT EXISTS idx_finance_recurring_wallet ON finance_recurring_rules(wallet_id);
CREATE INDEX IF NOT EXISTS idx_finance_recurring_category ON finance_recurring_rules(category_id);

ALTER TABLE finance_transactions ADD COLUMN recurring_rule_id INTEGER REFERENCES finance_recurring_rules(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_finance_tx_recurring_rule ON finance_transactions(recurring_rule_id);
`,
	},
	{
		Version: 3,
		Name:    "money: seed category icons",
		SQL: `
UPDATE finance_categories SET icon = 'utensils' WHERE id = 1 AND icon = '';
UPDATE finance_categories SET icon = 'car' WHERE id = 2 AND icon = '';
UPDATE finance_categories SET icon = 'house' WHERE id = 3 AND icon = '';
UPDATE finance_categories SET icon = 'zap' WHERE id = 4 AND icon = '';
UPDATE finance_categories SET icon = 'shopping-bag' WHERE id = 5 AND icon = '';
UPDATE finance_categories SET icon = 'heart-pulse' WHERE id = 6 AND icon = '';
UPDATE finance_categories SET icon = 'clapperboard' WHERE id = 7 AND icon = '';
UPDATE finance_categories SET icon = 'graduation-cap' WHERE id = 8 AND icon = '';
UPDATE finance_categories SET icon = 'plane' WHERE id = 9 AND icon = '';
UPDATE finance_categories SET icon = 'sparkles' WHERE id = 10 AND icon = '';
UPDATE finance_categories SET icon = 'gift' WHERE id = 11 AND icon = '';
UPDATE finance_categories SET icon = 'receipt' WHERE id = 12 AND icon = '';
UPDATE finance_categories SET icon = 'shapes' WHERE id = 13 AND icon = '';
UPDATE finance_categories SET icon = 'banknote' WHERE id = 14 AND icon = '';
UPDATE finance_categories SET icon = 'briefcase' WHERE id = 15 AND icon = '';
UPDATE finance_categories SET icon = 'laptop' WHERE id = 16 AND icon = '';
UPDATE finance_categories SET icon = 'trending-up' WHERE id = 17 AND icon = '';
UPDATE finance_categories SET icon = 'coins' WHERE id = 18 AND icon = '';
UPDATE finance_categories SET icon = 'utensils-crossed' WHERE id = 101 AND icon = '';
UPDATE finance_categories SET icon = 'shopping-cart' WHERE id = 102 AND icon = '';
UPDATE finance_categories SET icon = 'coffee' WHERE id = 103 AND icon = '';
UPDATE finance_categories SET icon = 'fuel' WHERE id = 111 AND icon = '';
UPDATE finance_categories SET icon = 'bus' WHERE id = 112 AND icon = '';
UPDATE finance_categories SET icon = 'car' WHERE id = 113 AND icon = '';
UPDATE finance_categories SET icon = 'key-round' WHERE id = 121 AND icon = '';
UPDATE finance_categories SET icon = 'landmark' WHERE id = 122 AND icon = '';
UPDATE finance_categories SET icon = 'wrench' WHERE id = 123 AND icon = '';
UPDATE finance_categories SET icon = 'zap' WHERE id = 131 AND icon = '';
UPDATE finance_categories SET icon = 'droplet' WHERE id = 132 AND icon = '';
UPDATE finance_categories SET icon = 'wifi' WHERE id = 133 AND icon = '';
UPDATE finance_categories SET icon = 'shirt' WHERE id = 141 AND icon = '';
UPDATE finance_categories SET icon = 'smartphone' WHERE id = 142 AND icon = '';
UPDATE finance_categories SET icon = 'package' WHERE id = 143 AND icon = '';
UPDATE finance_categories SET icon = 'pill' WHERE id = 151 AND icon = '';
UPDATE finance_categories SET icon = 'stethoscope' WHERE id = 152 AND icon = '';
UPDATE finance_categories SET icon = 'dumbbell' WHERE id = 153 AND icon = '';
UPDATE finance_categories SET icon = 'gamepad-2' WHERE id = 161 AND icon = '';
UPDATE finance_categories SET icon = 'ticket' WHERE id = 162 AND icon = '';
UPDATE finance_categories SET icon = 'graduation-cap' WHERE id = 171 AND icon = '';
UPDATE finance_categories SET icon = 'book-open' WHERE id = 172 AND icon = '';
UPDATE finance_categories SET icon = 'plane-takeoff' WHERE id = 181 AND icon = '';
UPDATE finance_categories SET icon = 'bed' WHERE id = 182 AND icon = '';
UPDATE finance_categories SET icon = 'train-front' WHERE id = 183 AND icon = '';
UPDATE finance_categories SET icon = 'repeat' WHERE id = 191 AND icon = '';
UPDATE finance_categories SET icon = 'shield' WHERE id = 192 AND icon = '';
`,
	},
}
