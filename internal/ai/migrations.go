package ai

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "ai: providers, models, chat sessions, messages, audit log",
		SQL: `
CREATE TABLE IF NOT EXISTS ai_providers (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	base_url TEXT NOT NULL,
	key_ref TEXT NOT NULL DEFAULT '',
	default_model TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	is_keyroute_preset INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_models (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	provider_id INTEGER NOT NULL REFERENCES ai_providers(id) ON DELETE CASCADE,
	model_id TEXT NOT NULL,
	display_name TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	supports_tools INTEGER NOT NULL DEFAULT 1,
	context_limit INTEGER NOT NULL DEFAULT 0,
	fetched_at TEXT NOT NULL,
	UNIQUE(provider_id, model_id)
);

CREATE TABLE IF NOT EXISTS ai_chat_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT '',
	provider_id INTEGER NOT NULL DEFAULT 0,
	model TEXT NOT NULL DEFAULT '',
	auto_approve INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_chat_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	session_id INTEGER NOT NULL REFERENCES ai_chat_sessions(id) ON DELETE CASCADE,
	role TEXT NOT NULL,
	content TEXT NOT NULL DEFAULT '',
	tool_calls_json TEXT NOT NULL DEFAULT '',
	tool_call_id TEXT NOT NULL DEFAULT '',
	tool_name TEXT NOT NULL DEFAULT '',
	tool_args_json TEXT NOT NULL DEFAULT '',
	tool_result_json TEXT NOT NULL DEFAULT '',
	approval_status TEXT NOT NULL DEFAULT 'none',
	status TEXT NOT NULL DEFAULT 'done',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ai_messages_session ON ai_chat_messages(session_id, id);

CREATE TABLE IF NOT EXISTS audit_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	actor TEXT NOT NULL DEFAULT 'ai',
	session_id INTEGER NOT NULL DEFAULT 0,
	tool_name TEXT NOT NULL,
	module TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT '',
	entity_id INTEGER NOT NULL DEFAULT 0,
	args_json TEXT NOT NULL DEFAULT '',
	before_json TEXT NOT NULL DEFAULT '',
	after_json TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'ok',
	error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	undone_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_log(id DESC);

CREATE TABLE IF NOT EXISTS ai_memories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	content TEXT NOT NULL,
	pinned INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS note_embeddings (
	note_id INTEGER PRIMARY KEY,
	model TEXT NOT NULL,
	dim INTEGER NOT NULL,
	vector_json TEXT NOT NULL,
	content_hash TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	},
	{
		Version: 2,
		Name:    "ai: automations and runs",
		SQL: `
CREATE TABLE IF NOT EXISTS ai_automations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	prompt TEXT NOT NULL,
	schedule_kind TEXT NOT NULL CHECK(schedule_kind IN ('daily','weekdays','weekly','monthly')),
	time_of_day TEXT NOT NULL DEFAULT '08:00',
	weekday INTEGER NOT NULL DEFAULT 0,
	day_of_month INTEGER NOT NULL DEFAULT 1,
	provider_id INTEGER NOT NULL DEFAULT 0,
	model TEXT NOT NULL DEFAULT '',
	approval_policy TEXT NOT NULL DEFAULT 'read_only' CHECK(approval_policy IN ('read_only','auto_approve')),
	deliver_notification INTEGER NOT NULL DEFAULT 1,
	deliver_today INTEGER NOT NULL DEFAULT 1,
	deliver_journal INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	last_slot TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ai_automations_enabled ON ai_automations(enabled);

CREATE TABLE IF NOT EXISTS ai_automation_runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	automation_id INTEGER NOT NULL REFERENCES ai_automations(id) ON DELETE CASCADE,
	automation_name TEXT NOT NULL DEFAULT '',
	trigger TEXT NOT NULL DEFAULT 'schedule',
	status TEXT NOT NULL DEFAULT 'running',
	output_md TEXT NOT NULL DEFAULT '',
	error TEXT NOT NULL DEFAULT '',
	tool_calls INTEGER NOT NULL DEFAULT 0,
	run_date TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	finished_at TEXT NOT NULL DEFAULT '',
	acknowledged INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_ai_automation_runs_automation ON ai_automation_runs(automation_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_ai_automation_runs_visible ON ai_automation_runs(run_date, acknowledged, automation_id, status);
`,
	},
}
