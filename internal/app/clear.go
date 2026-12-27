package app

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ClearCategory describes one selectable data group on the Clear all data page.
type ClearCategory struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Count       int    `json:"count"`
}

// ClearResult summarizes what a ClearData call removed.
type ClearResult struct {
	Categories []string `json:"categories"`
	Removed    int      `json:"removed"`
	Files      int      `json:"files"`
	Secrets    int      `json:"secrets"`
	Modules    []string `json:"modules"`
}

type attachRule struct {
	owner string
	dir   string
}

type clearSpec struct {
	key             string
	label           string
	description     string
	tables          []string
	countSQL        []string
	attachments     []attachRule
	allFiles        bool
	settings        bool
	settingPrefix   string
	secrets         []string
	secretQueries   []string
	providerRefs    bool
	tagModules      []string
	activity        []string
	linkModules     []string
	stopAI          bool
	stopAutomations bool
	syncMCP         bool
	modules         []string
}

// appSecretKeys are the app-level secret names stored outside the database.
// Provider keys (ai_provider_<id>) are tracked through ai_providers.key_ref.
var appSecretKeys = []string{
	"mcp_token",
	"sync_key",
	"sync_supabase_anon_key",
	"sync_firebase_api_key",
	"app_lock",
	"calendar_google_client_id",
	"calendar_google_client_secret",
	"calendar_google_oauth",
}

var calendarSecretQueries = []string{`SELECT 'calendar_password_' || id FROM calendar_accounts`}

// clearSpecs is the canonical, ordered list of data groups that can be cleared.
func clearSpecs() []clearSpec {
	return []clearSpec{
		{
			key:         "projects",
			label:       "Projects & boards",
			description: "Projects, boards, columns, collaborators and updates. Cards inside projects are deleted too; standalone tasks stay.",
			tables:      []string{"project_updates", "project_collaborators", "board_columns", "boards", "projects"},
			countSQL:    []string{`SELECT COUNT(*) FROM tasks WHERE project_id IS NOT NULL`},
			tagModules:  []string{"projects"},
			activity:    []string{"projects"},
			linkModules: []string{"projects"},
			modules:     []string{"projects", "todos"},
		},
		{
			key:         "todos",
			label:       "Todos & tasks",
			description: "All tasks, checklist items, comments and task dependencies, including cards that belong to projects.",
			tables:      []string{"task_dependencies", "task_checklist_items", "task_comments", "tasks"},
			tagModules:  []string{"todos"},
			activity:    []string{"todos"},
			linkModules: []string{"todos"},
			modules:     []string{"todos", "projects"},
		},
		{
			key:         "planner",
			label:       "Daily planner",
			description: "Time blocks on your daily plan. Linked tasks stay in Todos.",
			tables:      []string{"planner_blocks"},
			activity:    []string{"planner"},
			modules:     []string{"planner"},
		},
		{
			key:         "focus",
			label:       "Focus sessions",
			description: "Pomodoro/focus session timer history. Business time entries and habit check-ins created by sessions stay.",
			tables:      []string{"focus_sessions"},
			modules:     []string{"focus", "business", "habits", "planner"},
		},
		{
			key:         "habits",
			label:       "Habits & quit tracking",
			description: "Habits, check-ins, quit slips and resisted urges.",
			tables:      []string{"habit_urges", "habit_slips", "habit_logs", "habits"},
			tagModules:  []string{"habits"},
			activity:    []string{"habits"},
			linkModules: []string{"habits"},
			modules:     []string{"habits"},
		},
		{
			key:         "journal",
			label:       "Journal entries",
			description: "Daily journal entries, reflections, moods, gratitudes, audio memos and their tags.",
			tables:      []string{"journal_entries"},
			attachments: []attachRule{{owner: "journal", dir: "journal"}},
			tagModules:  []string{"journal"},
			activity:    []string{"journal"},
			modules:     []string{"journal"},
		},
		{
			key:         "goals",
			label:       "Goals & milestones",
			description: "Goals, milestones, progress and their tags.",
			tables:      []string{"goal_milestones", "goals"},
			tagModules:  []string{"goals"},
			activity:    []string{"goals"},
			modules:     []string{"goals"},
		},
		{
			key:         "notes",
			label:       "Notes & notebooks",
			description: "Notes, notebooks, links, templates, Obsidian vault mappings, brainstorm cards and their attachments.",
			tables:      []string{"brainstorm_cards", "note_links", "notes", "notebooks", "note_templates", "obsidian_files", "obsidian_vaults"},
			attachments: []attachRule{{owner: "notes", dir: "notes"}},
			tagModules:  []string{"notes"},
			activity:    []string{"notes"},
			linkModules: []string{"notes"},
			modules:     []string{"notes"},
		},
		{
			key:         "bookmarks",
			label:       "Bookmarks & highlights",
			description: "Saved link bookmarks, collections, highlights, tags and link-health metadata.",
			tables:      []string{"bookmark_highlights", "bookmarks", "bookmark_collections"},
			tagModules:  []string{"bookmarks"},
			activity:    []string{"bookmarks"},
			modules:     []string{"bookmarks"},
		},
		{
			key:         "media",
			label:       "Library (watch & read history)",
			description: "Books, movies, series, anime, documentaries and learning entries, progress, notes, tags and history timeline.",
			tables:      []string{"media_events", "media_entries"},
			tagModules:  []string{"media"},
			activity:    []string{"media"},
			modules:     []string{"media"},
		},
		{
			key:         "skills",
			label:       "Skills",
			description: "Skills, practice logs, goals, resources, certificates and their attachments.",
			tables:      []string{"skill_logs", "skill_goals", "skill_resources", "skill_certificates", "skills"},
			attachments: []attachRule{{owner: "skills", dir: "skills"}},
			tagModules:  []string{"skills"},
			activity:    []string{"skills"},
			linkModules: []string{"skills"},
			modules:     []string{"skills"},
		},
		{
			key:           "schedule",
			label:         "Schedule & calendars",
			description:   "Calendar books, ICS subscriptions, Google/CalDAV sync connections, events, links and reminder history.",
			tables:        []string{"calendar_event_map", "calendar_accounts", "event_reminder_fires", "event_links", "events", "ics_subscriptions", "calendar_books"},
			secretQueries: calendarSecretQueries,
			activity:      []string{"schedule"},
			modules:       []string{"schedule"},
		},
		{
			key:         "money",
			label:       "Money & budgets",
			description: "Personal wallets, categories, transactions, transfers, budgets/envelopes, subscriptions and history, recurring income/expense rules, flexible plan items and money settings. The currency catalog and exchange rates stay.",
			tables: []string{
				"finance_subscription_history", "finance_plan_items", "finance_transfers", "finance_transactions",
				"finance_recurring_rules", "finance_subscriptions", "finance_budgets", "finance_categories", "finance_wallets",
			},
			settingPrefix: "money_",
			activity:      []string{"money"},
			modules:       []string{"money"},
		},
		{
			key:         "business",
			label:       "Business",
			description: "Clients, deals, products, invoices, payments, money entries, budgets, recurring bills, subscriptions, subscription price history, time entries and receipts.",
			tables: []string{
				"subscription_price_history", "budgets", "recurring_money_rules",
				"invoice_items", "payments", "invoices", "deals", "money_entries", "time_entries",
				"products", "money_categories", "deal_stages", "clients",
			},
			attachments: []attachRule{{owner: "business_money", dir: "business"}},
			tagModules:  []string{"business%"},
			activity:    []string{"business%"},
			modules:     []string{"business"},
		},
		{
			key:         "whiteboards",
			label:       "Whiteboards",
			description: "Whiteboards, nodes and connections.",
			tables:      []string{"whiteboard_edges", "whiteboard_nodes", "whiteboards"},
			activity:    []string{"whiteboards"},
			modules:     []string{"whiteboards"},
		},
		{
			key:         "ai_chats",
			label:       "AI chat history",
			description: "Every chat session and message. Providers, models and API keys stay.",
			tables:      []string{"ai_chat_messages", "ai_chat_sessions"},
			stopAI:      true,
			modules:     []string{"ai"},
		},
		{
			key:             "ai_automations",
			label:           "AI automations & run history",
			description:     "Scheduled AI jobs, their prompts and saved run results.",
			tables:          []string{"ai_automation_runs", "ai_automations"},
			stopAutomations: true,
			modules:         []string{"ai"},
		},
		{
			key:             "ai_providers",
			label:           "AI providers & models",
			description:     "Providers, fetched model lists and their stored API keys.",
			tables:          []string{"ai_models", "ai_providers"},
			providerRefs:    true,
			stopAI:          true,
			stopAutomations: true,
			modules:         []string{"ai"},
		},
		{
			key:         "mcp",
			label:       "MCP client servers & call log",
			description: "Connected MCP servers, their discovered tools and the call history. The local MCP server and its token stay.",
			tables:      []string{"mcp_server_tools", "mcp_servers", "mcp_call_log"},
			syncMCP:     true,
			modules:     []string{"mcp"},
		},
		{
			key:         "reports",
			label:       "Reports & updates",
			description: "Saved daily and weekly progress reports and weekly review answers.",
			tables:      []string{"reports", "weekly_reviews"},
			modules:     []string{"analysis"},
		},
		{
			key:         "tags",
			label:       "Tags & tag links",
			description: "All tags and every link between tags and records.",
			tables:      []string{"tag_links", "tags"},
			modules:     []string{"todos", "projects", "notes", "bookmarks", "media", "skills"},
		},
		{
			key:         "logs",
			label:       "Activity & audit logs",
			description: "The activity timeline and the AI tool audit log.",
			tables:      []string{"activity_log", "audit_log"},
			modules:     []string{"ai", "analysis"},
		},
		{
			key:         "attachments",
			label:       "Attachment files",
			description: "Every stored attachment row and file, including note, skill, receipt and journal audio memo files. Clearing Notes, Skills, Business or Journal already removes their own attachments.",
			allFiles:    true,
			modules:     []string{"notes", "skills", "business", "journal"},
		},
		{
			key:           "secrets",
			label:         "API keys, tokens, sync key & app lock",
			description:   "AI provider API keys, the local MCP token, Cloud Sync keys, Google/CalDAV credentials and the app lock PIN stored in the OS keychain or secure storage.",
			secrets:       append([]string(nil), appSecretKeys...),
			secretQueries: calendarSecretQueries,
			providerRefs:  true,
			modules:       []string{"ai", "mcp", "schedule"},
		},
		{
			key:         "settings",
			label:       "Settings & preferences",
			description: "Profile, timezone, week start, currency, backup folder, report schedule, MCP port and other saved settings. Secrets are separate.",
			settings:    true,
			modules:     []string{},
		},
	}
}

func escapeSettingPrefix(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

func specByKey() map[string]clearSpec {
	out := map[string]clearSpec{}
	for _, s := range clearSpecs() {
		out[s.key] = s
	}
	return out
}

// ClearCategories returns every data group with its current row count.
func (rt *Runtime) ClearCategories() ([]ClearCategory, error) {
	db := rt.Store.DB()
	specs := clearSpecs()
	out := make([]ClearCategory, 0, len(specs))
	for _, spec := range specs {
		n := 0
		for _, table := range spec.tables {
			c, err := countRows(db, `SELECT COUNT(*) FROM `+table)
			if err != nil {
				return nil, fmt.Errorf("count %s: %w", table, err)
			}
			n += c
		}
		for _, q := range spec.countSQL {
			c, err := countRows(db, q)
			if err != nil {
				return nil, err
			}
			n += c
		}
		if len(spec.attachments) > 0 {
			owners := make([]any, 0, len(spec.attachments))
			for _, a := range spec.attachments {
				owners = append(owners, a.owner)
			}
			c, err := countRows(db, `SELECT COUNT(*) FROM attachments WHERE owner_module IN (`+placeholders(len(owners))+`)`, owners...)
			if err != nil {
				return nil, err
			}
			n += c
		}
		if spec.allFiles {
			c, err := countRows(db, `SELECT COUNT(*) FROM attachments`)
			if err != nil {
				return nil, err
			}
			n += c
		}
		if spec.settings {
			c, err := countRows(db, `SELECT COUNT(*) FROM settings`)
			if err != nil {
				return nil, err
			}
			n += c
		}
		if spec.settingPrefix != "" {
			c, err := countRows(db, `SELECT COUNT(*) FROM settings WHERE key LIKE ? ESCAPE '\'`, escapeSettingPrefix(spec.settingPrefix)+"%")
			if err != nil {
				return nil, err
			}
			n += c
		}
		if len(spec.secrets) > 0 || spec.providerRefs {
			n += rt.countSecrets(spec)
		}
		out = append(out, ClearCategory{
			Key:         spec.key,
			Label:       spec.label,
			Description: spec.description,
			Count:       n,
		})
	}
	return out, nil
}

func (rt *Runtime) countSecrets(spec clearSpec) int {
	seen := map[string]bool{}
	n := 0
	count := func(key string) {
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		if v, _ := rt.Secrets.Get(key); strings.TrimSpace(v) != "" {
			n++
		}
	}
	for _, k := range spec.secrets {
		count(k)
	}
	for _, q := range spec.secretQueries {
		rows, err := rt.Store.DB().Query(q)
		if err != nil {
			continue
		}
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err == nil {
				count(key)
			}
		}
		_ = rows.Close()
	}
	if spec.providerRefs {
		refs, err := readProviderRefs(rt.Store.DB())
		if err == nil {
			for _, ref := range refs {
				count(ref)
			}
		}
	}
	return n
}

// ClearData deletes the selected data categories in one transaction, removes
// their attachment files and stored secrets, and reports the affected modules.
func (rt *Runtime) ClearData(keys []string) (ClearResult, error) {
	res := ClearResult{Categories: []string{}, Modules: []string{}}
	byKey := specByKey()
	seen := map[string]bool{}
	var selected []clearSpec
	for _, raw := range keys {
		k := strings.ToLower(strings.TrimSpace(raw))
		if k == "" || seen[k] {
			continue
		}
		spec, ok := byKey[k]
		if !ok {
			return res, fmt.Errorf("unknown data category %q", raw)
		}
		seen[k] = true
		selected = append(selected, spec)
		res.Categories = append(res.Categories, k)
	}
	if len(selected) == 0 {
		return res, errors.New("choose at least one category to clear")
	}

	stopAI, stopAutomations, syncMCP, allFiles := false, false, false, false
	var secretKeysToDelete []string
	addSecret := func(key string) {
		key = strings.TrimSpace(key)
		if key == "" {
			return
		}
		for _, existing := range secretKeysToDelete {
			if existing == key {
				return
			}
		}
		secretKeysToDelete = append(secretKeysToDelete, key)
	}
	for _, spec := range selected {
		if spec.stopAI {
			stopAI = true
		}
		if spec.stopAutomations {
			stopAutomations = true
		}
		if spec.syncMCP {
			syncMCP = true
		}
		if spec.allFiles {
			allFiles = true
		}
		for _, k := range spec.secrets {
			addSecret(k)
		}
		for _, q := range spec.secretQueries {
			rows, err := rt.Store.DB().Query(q)
			if err != nil {
				continue
			}
			for rows.Next() {
				var key string
				if err := rows.Scan(&key); err == nil {
					addSecret(key)
				}
			}
			_ = rows.Close()
		}
	}
	if stopAI {
		rt.AI.StopAll()
	}
	if stopAutomations {
		rt.AI.StopAutomationRuns()
	}

	tx, err := rt.Store.DB().Begin()
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()

	var files []string
	for _, spec := range selected {
		if spec.providerRefs {
			refs, err := readProviderRefs(tx)
			if err != nil {
				return res, err
			}
			for _, ref := range refs {
				addSecret(ref)
			}
		}
		if len(spec.attachments) > 0 {
			owners := make([]any, 0, len(spec.attachments))
			dirByOwner := map[string]string{}
			for _, a := range spec.attachments {
				owners = append(owners, a.owner)
				dirByOwner[a.owner] = a.dir
			}
			in := placeholders(len(owners))
			rows, err := tx.Query(`SELECT stored_name, owner_module FROM attachments WHERE owner_module IN (`+in+`)`, owners...)
			if err != nil {
				return res, err
			}
			for rows.Next() {
				var stored, owner string
				if err := rows.Scan(&stored, &owner); err != nil {
					rows.Close()
					return res, err
				}
				if f := attachmentFilePath(rt.Paths.Attachments, dirByOwner[owner], stored); f != "" {
					files = append(files, f)
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return res, err
			}
			rows.Close()
			r, err := tx.Exec(`DELETE FROM attachments WHERE owner_module IN (`+in+`)`, owners...)
			if err != nil {
				return res, fmt.Errorf("clear attachments: %w", err)
			}
			res.Removed += rowsAffected(r)
		}
		if spec.allFiles {
			rows, err := tx.Query(`SELECT stored_name, owner_module FROM attachments`)
			if err != nil {
				return res, err
			}
			for rows.Next() {
				var stored, owner string
				if err := rows.Scan(&stored, &owner); err != nil {
					rows.Close()
					return res, err
				}
				if f := attachmentFilePath(rt.Paths.Attachments, attachDirForOwner(owner), stored); f != "" {
					files = append(files, f)
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return res, err
			}
			rows.Close()
			r, err := tx.Exec(`DELETE FROM attachments`)
			if err != nil {
				return res, fmt.Errorf("clear attachments: %w", err)
			}
			res.Removed += rowsAffected(r)
		}
		for _, table := range spec.tables {
			r, err := tx.Exec(`DELETE FROM ` + table)
			if err != nil {
				return res, fmt.Errorf("clear %s: %w", table, err)
			}
			res.Removed += rowsAffected(r)
		}
		for _, mod := range spec.tagModules {
			n, err := deleteByModule(tx, "tag_links", "entity_module", mod)
			if err != nil {
				return res, err
			}
			res.Removed += n
		}
		for _, mod := range spec.activity {
			n, err := deleteByModule(tx, "activity_log", "entity_module", mod)
			if err != nil {
				return res, err
			}
			res.Removed += n
		}
		for _, mod := range spec.linkModules {
			n, err := deleteByModule(tx, "event_links", "module", mod)
			if err != nil {
				return res, err
			}
			res.Removed += n
		}
		if spec.settings {
			r, err := tx.Exec(`DELETE FROM settings`)
			if err != nil {
				return res, fmt.Errorf("clear settings: %w", err)
			}
			res.Removed += rowsAffected(r)
		}
		if spec.settingPrefix != "" {
			r, err := tx.Exec(`DELETE FROM settings WHERE key LIKE ? ESCAPE '\'`, escapeSettingPrefix(spec.settingPrefix)+"%")
			if err != nil {
				return res, fmt.Errorf("clear module settings: %w", err)
			}
			res.Removed += rowsAffected(r)
		}
		if spec.providerRefs {
			if _, err := tx.Exec(`UPDATE ai_providers SET key_ref = '' WHERE key_ref <> ''`); err != nil {
				return res, fmt.Errorf("clear provider keys: %w", err)
			}
		}
		if len(spec.secrets) > 0 {
			for _, k := range spec.secrets {
				addSecret(k)
			}
		}
	}

	// Cards removed by a project cascade leave tag, activity and event links behind.
	for _, clean := range []struct{ table, col string }{
		{"tag_links", "entity_module"},
		{"activity_log", "entity_module"},
		{"event_links", "module"},
	} {
		r, err := tx.Exec(`DELETE FROM ` + clean.table + ` WHERE ` + clean.col + ` = 'todos' AND entity_id NOT IN (SELECT id FROM tasks)`)
		if err != nil {
			return res, fmt.Errorf("clean %s: %w", clean.table, err)
		}
		res.Removed += rowsAffected(r)
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}

	for _, f := range files {
		if err := os.Remove(f); err == nil {
			res.Files++
		}
	}
	if allFiles {
		entries, err := os.ReadDir(rt.Paths.Attachments)
		if err == nil {
			for _, e := range entries {
				if err := os.RemoveAll(filepath.Join(rt.Paths.Attachments, e.Name())); err == nil {
					res.Files++
				}
			}
		}
	}
	for _, k := range secretKeysToDelete {
		if v, _ := rt.Secrets.Get(k); strings.TrimSpace(v) != "" {
			res.Secrets++
		}
		_ = rt.Secrets.Delete(k)
	}
	modSeen := map[string]bool{}
	for _, spec := range selected {
		for _, m := range spec.modules {
			if !modSeen[m] {
				modSeen[m] = true
				res.Modules = append(res.Modules, m)
			}
		}
	}
	if syncMCP {
		rt.MCP.SyncTools()
	}
	return res, nil
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

type rowsQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func countRows(q rowQuerier, query string, args ...any) (int, error) {
	var n int
	err := q.QueryRow(query, args...).Scan(&n)
	return n, err
}

func readProviderRefs(q rowsQuerier) ([]string, error) {
	rows, err := q.Query(`SELECT key_ref FROM ai_providers WHERE key_ref <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func rowsAffected(r sql.Result) int {
	n, err := r.RowsAffected()
	if err != nil {
		return 0
	}
	return int(n)
}

func deleteByModule(tx *sql.Tx, table, col, pattern string) (int, error) {
	var r sql.Result
	var err error
	if strings.Contains(pattern, "%") {
		r, err = tx.Exec(`DELETE FROM `+table+` WHERE `+col+` LIKE ?`, pattern)
	} else {
		r, err = tx.Exec(`DELETE FROM `+table+` WHERE `+col+` = ?`, pattern)
	}
	if err != nil {
		return 0, fmt.Errorf("clean %s: %w", table, err)
	}
	return rowsAffected(r), nil
}

func attachDirForOwner(owner string) string {
	switch owner {
	case "notes":
		return "notes"
	case "skills":
		return "skills"
	case "business_money":
		return "business"
	default:
		return owner
	}
}

// attachmentFilePath resolves a stored attachment file strictly inside its
// owner folder. stored_name comes from the database (and can arrive through a
// tampered backup or restored row), so path components are always stripped;
// an unsafe/empty name returns "" instead of escaping the attachments folder.
func attachmentFilePath(attachmentsDir, ownerDir, stored string) string {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return ""
	}
	base := filepath.Base(strings.ReplaceAll(stored, "\\", "/"))
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return ""
	}
	// Only the final path component is kept for the owner folder too.
	ownerDir = filepath.Base(strings.TrimSpace(ownerDir))
	if ownerDir == "" || ownerDir == "." || ownerDir == ".." || ownerDir == string(filepath.Separator) {
		ownerDir = "misc"
	}
	return filepath.Join(attachmentsDir, ownerDir, base)
}
