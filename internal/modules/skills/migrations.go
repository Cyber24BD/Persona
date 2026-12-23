package skills

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "skills: skills, progress logs, goals, resources, certificates",
		SQL: `
CREATE TABLE IF NOT EXISTS skills (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT 'General',
	description_md TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#6d3fc0',
	icon TEXT NOT NULL DEFAULT 'graduation-cap',
	status TEXT NOT NULL DEFAULT 'learning',
	progress INTEGER NOT NULL DEFAULT 0,
	level INTEGER NOT NULL DEFAULT 0,
	start_date TEXT NOT NULL DEFAULT '',
	target_date TEXT NOT NULL DEFAULT '',
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skills_status ON skills(status, archived_at);

CREATE TABLE IF NOT EXISTS skill_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	skill_id INTEGER NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
	date TEXT NOT NULL,
	minutes INTEGER NOT NULL DEFAULT 0,
	progress_delta INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skill_logs_skill_date ON skill_logs(skill_id, date);

CREATE TABLE IF NOT EXISTS skill_goals (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	skill_id INTEGER NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	done INTEGER NOT NULL DEFAULT 0,
	due_date TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skill_goals_skill ON skill_goals(skill_id, position);

CREATE TABLE IF NOT EXISTS skill_resources (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	skill_id INTEGER NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'link',
	status TEXT NOT NULL DEFAULT 'planned',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skill_resources_skill ON skill_resources(skill_id, id);

CREATE TABLE IF NOT EXISTS skill_certificates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	skill_id INTEGER NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	issuer TEXT NOT NULL DEFAULT '',
	issued_on TEXT NOT NULL DEFAULT '',
	expires_on TEXT NOT NULL DEFAULT '',
	credential_id TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	attachment_id INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skill_certificates_skill ON skill_certificates(skill_id, id);
`,
	},
	{
		Version: 2,
		Name:    "skills: analytics index for practice dates",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_skill_logs_date ON skill_logs(date, skill_id, minutes);
`,
	},
}
