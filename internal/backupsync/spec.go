package backupsync

import (
	"errors"
	"strconv"
	"strings"
)

// RefKind describes how an integer reference column is converted to a global
// object reference during sync.
type RefKind int

const (
	RefForeignKey RefKind = iota
	RefPolymorphic
)

// RefSpec describes one reference column in a synced table.
type RefSpec struct {
	Column       string
	Kind         RefKind
	Table        string // target table for RefForeignKey
	ModuleColumn string // label column for RefPolymorphic
	Nullable     bool   // unresolved/nil maps to SQL NULL instead of 0
	Required     bool   // unresolved target defers/skips applying this row
}

// uidResolver resolves a local table row id to its sync UID. It returns ""
// when the target row does not exist.
type uidResolver func(table string, id int64) (string, error)

// Spec describes how one local table participates in sync.
type Spec struct {
	Name           string
	Special        string // "settings" for the settings key/value table
	Module         string // module label used for change notifications
	LocalOnly      []string
	InsertDefaults map[string]any
	Refs           []RefSpec
	Seed           func(id int64, row map[string]any) (name string, pristine bool)
	Natural        func(row map[string]any, resolve uidResolver) (string, error)
	CanSync        func(row map[string]any) bool
}

// RefMap returns refs indexed by column name.
func (s *Spec) RefMap() map[string]RefSpec {
	out := make(map[string]RefSpec, len(s.Refs))
	for _, r := range s.Refs {
		out[r.Column] = r
	}
	return out
}

// LocalOnlySet returns the local-only column set.
func (s *Spec) LocalOnlySet() map[string]bool {
	out := make(map[string]bool, len(s.LocalOnly))
	for _, c := range s.LocalOnly {
		out[c] = true
	}
	return out
}

// tableOrder is the dependency-friendly order for scanning, pushing and
// applying objects. Soft references are patched in a retry pass, so cycles
// such as attachments <-> money_entries converge.
var tableOrder = []string{
	"settings",
	"tags",
	"finance_currencies",
	"finance_rates",
	"finance_wallets",
	"finance_categories",
	"finance_budgets",
	"finance_subscriptions",
	"finance_subscription_history",
	"finance_recurring_rules",
	"finance_transactions",
	"finance_transfers",
	"finance_plan_items",
	"money_categories",
	"budgets",
	"deal_stages",
	"calendar_books",
	"projects",
	"project_collaborators",
	"project_updates",
	"boards",
	"board_columns",
	"tasks",
	"task_dependencies",
	"task_checklist_items",
	"task_comments",
	"planner_blocks",
	"habits",
	"habit_logs",
	"journal_entries",
	"goals",
	"goal_milestones",
	"notebooks",
	"note_templates",
	"notes",
	"note_links",
	"brainstorm_cards",
	"bookmark_collections",
	"bookmarks",
	"bookmark_highlights",
	"media_entries",
	"media_events",
	"skills",
	"skill_logs",
	"skill_goals",
	"skill_resources",
	"skill_certificates",
	"ics_subscriptions",
	"events",
	"event_links",
	"clients",
	"recurring_money_rules",
	"subscription_price_history",
	"deals",
	"products",
	"invoices",
	"invoice_items",
	"payments",
	"money_entries",
	"time_entries",
	"focus_sessions",
	"ai_providers",
	"ai_models",
	"ai_chat_sessions",
	"ai_chat_messages",
	"ai_automations",
	"ai_automation_runs",
	"mcp_servers",
	"mcp_server_tools",
	"reports",
	"weekly_reviews",
	"whiteboards",
	"whiteboard_nodes",
	"whiteboard_edges",
	"tag_links",
	"attachments",
}

// polymorphicModules maps module labels used in soft/polymorphic links to the
// table that owns the referenced record.
var polymorphicModules = map[string]string{
	"projects":         "projects",
	"todos":            "tasks",
	"habits":           "habits",
	"journal":          "journal_entries",
	"goals":            "goals",
	"notes":            "notes",
	"bookmarks":        "bookmarks",
	"media":            "media_entries",
	"skills":           "skills",
	"schedule":         "events",
	"business":         "clients",
	"business_client":  "clients",
	"business_deal":    "deals",
	"business_invoice": "invoices",
	"business_product": "products",
	"business_money":   "money_entries",
}

func polymorphicTable(module string) string {
	return polymorphicModules[strings.ToLower(strings.TrimSpace(module))]
}

var specList = buildSpecs()
var specByName = buildSpecIndex()

func buildSpecIndex() map[string]*Spec {
	out := make(map[string]*Spec, len(specList))
	for _, s := range specList {
		out[s.Name] = s
	}
	return out
}

func specFor(table string) *Spec { return specByName[table] }

func buildSpecs() []*Spec {
	dealNames := []string{"Lead", "Contacted", "Proposal", "Negotiation", "Won", "Lost"}
	dealWon := []int64{0, 0, 0, 0, 1, 0}
	dealLost := []int64{0, 0, 0, 0, 0, 1}

	tagLinksSpec := &Spec{
		Name:   "tag_links",
		Module: "",
		Refs: []RefSpec{
			{Column: "tag_id", Kind: RefForeignKey, Table: "tags", Required: true},
			{Column: "entity_id", Kind: RefPolymorphic, ModuleColumn: "entity_module", Required: true},
		},
		Natural: func(row map[string]any, resolve uidResolver) (string, error) {
			module := strings.ToLower(strings.TrimSpace(strVal(row["entity_module"])))
			target := polymorphicTable(module)
			if target == "" {
				return "", nil
			}
			tagID := intVal(row["tag_id"])
			entityID := intVal(row["entity_id"])
			if tagID <= 0 || entityID <= 0 {
				return "", nil
			}
			tagUID, err := resolve("tags", tagID)
			if err != nil {
				return "", err
			}
			entityUID, err := resolve(target, entityID)
			if err != nil {
				return "", err
			}
			if tagUID == "" || entityUID == "" {
				return "", nil
			}
			return tagUID + "|" + module + "|" + target + "|" + entityUID, nil
		},
		CanSync: func(row map[string]any) bool {
			module := strings.ToLower(strings.TrimSpace(strVal(row["entity_module"])))
			return polymorphicTable(module) != "" && intVal(row["tag_id"]) > 0 && intVal(row["entity_id"]) > 0
		},
	}

	specs := []*Spec{
		{
			Name:    "settings",
			Special: "settings",
		},
		{
			Name:    "tags",
			Module:  "",
			Natural: naturalLower("name"),
		},
		{
			Name:    "finance_currencies",
			Module:  "money",
			Natural: naturalLower("code"),
		},
		{
			Name:   "finance_rates",
			Module: "money",
			Refs: []RefSpec{
				{Column: "base_code", Kind: RefForeignKey, Table: "finance_currencies", Required: true},
				{Column: "quote_code", Kind: RefForeignKey, Table: "finance_currencies", Required: true},
			},
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				base := strings.ToLower(strings.TrimSpace(strVal(row["base_code"])))
				quote := strings.ToLower(strings.TrimSpace(strVal(row["quote_code"])))
				if base == "" || quote == "" {
					return "", nil
				}
				return base + "|" + quote, nil
			},
		},
		{
			Name:   "finance_wallets",
			Module: "money",
			Refs: []RefSpec{
				{Column: "currency", Kind: RefForeignKey, Table: "finance_currencies", Required: true},
			},
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				name := strings.ToLower(strings.TrimSpace(strVal(row["name"])))
				cur := strings.ToLower(strings.TrimSpace(strVal(row["currency"])))
				if name == "" || cur == "" {
					return "", nil
				}
				return name + "|" + cur, nil
			},
		},
		{
			Name:   "finance_categories",
			Module: "money",
			Refs: []RefSpec{
				{Column: "parent_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				name := strings.ToLower(strings.TrimSpace(strVal(row["name"])))
				if name == "" {
					return "", nil
				}
				kind := strings.ToLower(strings.TrimSpace(strVal(row["kind"])))
				parentID := intVal(row["parent_id"])
				parent := "root"
				if parentID > 0 {
					uid, err := resolve("finance_categories", parentID)
					if err != nil {
						return "", err
					}
					if uid == "" {
						return "", nil
					}
					parent = uid
				}
				return kind + "|" + name + "|" + parent, nil
			},
		},
		{
			Name:   "finance_budgets",
			Module: "money",
			LocalOnly: []string{
				"show_fired_key", "alert_fired_key",
			},
			InsertDefaults: map[string]any{
				"show_fired_key": "", "alert_fired_key": "",
			},
			Refs: []RefSpec{
				{Column: "category_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
				{Column: "wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Nullable: true},
			},
		},
		{
			Name:   "finance_subscriptions",
			Module: "money",
			LocalOnly: []string{
				"reminder_fired_for",
			},
			InsertDefaults: map[string]any{
				"reminder_fired_for": "",
			},
			Refs: []RefSpec{
				{Column: "wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Nullable: true},
				{Column: "category_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
			},
		},
		{
			Name:   "finance_subscription_history",
			Module: "money",
			Refs: []RefSpec{
				{Column: "subscription_id", Kind: RefForeignKey, Table: "finance_subscriptions", Required: true},
			},
		},
		{
			Name:   "finance_recurring_rules",
			Module: "money",
			LocalOnly: []string{
				"reminder_fired_for",
			},
			InsertDefaults: map[string]any{
				"reminder_fired_for": "",
			},
			Refs: []RefSpec{
				{Column: "wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Nullable: true},
				{Column: "category_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
				{Column: "budget_id", Kind: RefForeignKey, Table: "finance_budgets", Nullable: true},
			},
		},
		{
			Name:   "finance_transactions",
			Module: "money",
			Refs: []RefSpec{
				{Column: "wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Required: true},
				{Column: "category_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
				{Column: "budget_id", Kind: RefForeignKey, Table: "finance_budgets", Nullable: true},
				{Column: "recurring_rule_id", Kind: RefForeignKey, Table: "finance_recurring_rules", Nullable: true},
			},
		},
		{
			Name:   "finance_transfers",
			Module: "money",
			Refs: []RefSpec{
				{Column: "from_wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Required: true},
				{Column: "to_wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Required: true},
			},
		},
		{
			Name:   "finance_plan_items",
			Module: "money",
			Refs: []RefSpec{
				{Column: "wallet_id", Kind: RefForeignKey, Table: "finance_wallets", Nullable: true},
				{Column: "category_id", Kind: RefForeignKey, Table: "finance_categories", Nullable: true},
				{Column: "budget_id", Kind: RefForeignKey, Table: "finance_budgets", Nullable: true},
				{Column: "posted_transaction_id", Kind: RefForeignKey, Table: "finance_transactions", Nullable: true},
			},
		},
		{
			Name:    "money_categories",
			Module:  "business",
			Natural: naturalLower("name"),
		},
		{
			Name:   "budgets",
			Module: "business",
			LocalOnly: []string{
				"alert_fired_period", "alert_fired_status",
			},
			InsertDefaults: map[string]any{
				"alert_fired_period": "", "alert_fired_status": "",
			},
			Refs: []RefSpec{
				{Column: "category_id", Kind: RefForeignKey, Table: "money_categories", Nullable: true},
			},
		},
		{
			Name:   "deal_stages",
			Module: "business",
			Seed: func(id int64, row map[string]any) (string, bool) {
				if id < 1 || id > 6 {
					return "", false
				}
				i := int(id - 1)
				pristine := strVal(row["name"]) == dealNames[i] &&
					intVal(row["position"]) == int64(i) &&
					intVal(row["is_won"]) == dealWon[i] &&
					intVal(row["is_lost"]) == dealLost[i]
				return strings.ToLower(dealNames[i]), pristine
			},
		},
		{
			Name:   "calendar_books",
			Module: "schedule",
			Seed: func(id int64, row map[string]any) (string, bool) {
				if id != 1 {
					return "", false
				}
				pristine := strVal(row["name"]) == "Personal" &&
					strVal(row["color"]) == "#0f7a7a" &&
					intVal(row["visible"]) == 1 &&
					strVal(row["kind"]) == "local"
				return "personal", pristine
			},
		},
		{
			Name:   "projects",
			Module: "projects",
			Refs: []RefSpec{
				{Column: "client_id", Kind: RefForeignKey, Table: "clients"},
			},
		},
		{
			Name:   "project_collaborators",
			Module: "projects",
			Refs: []RefSpec{
				{Column: "project_id", Kind: RefForeignKey, Table: "projects", Required: true},
			},
		},
		{
			Name:   "project_updates",
			Module: "projects",
			Refs: []RefSpec{
				{Column: "project_id", Kind: RefForeignKey, Table: "projects", Required: true},
			},
		},
		{
			Name:   "boards",
			Module: "projects",
			Refs: []RefSpec{
				{Column: "project_id", Kind: RefForeignKey, Table: "projects", Required: true},
			},
		},
		{
			Name:   "board_columns",
			Module: "projects",
			Refs: []RefSpec{
				{Column: "board_id", Kind: RefForeignKey, Table: "boards", Required: true},
			},
		},
		{
			Name:   "tasks",
			Module: "todos",
			LocalOnly: []string{
				"reminder_fired_at",
			},
			InsertDefaults: map[string]any{
				"reminder_fired_at": "",
			},
			Refs: []RefSpec{
				{Column: "project_id", Kind: RefForeignKey, Table: "projects", Nullable: true},
				{Column: "board_id", Kind: RefForeignKey, Table: "boards", Nullable: true},
				{Column: "column_id", Kind: RefForeignKey, Table: "board_columns", Nullable: true},
			},
		},
		{
			Name:   "task_dependencies",
			Module: "todos",
			Refs: []RefSpec{
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks", Required: true},
				{Column: "depends_on_task_id", Kind: RefForeignKey, Table: "tasks", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				taskUID, err := resolve("tasks", intVal(row["task_id"]))
				if err != nil || taskUID == "" {
					return "", err
				}
				depUID, err := resolve("tasks", intVal(row["depends_on_task_id"]))
				if err != nil || depUID == "" {
					return "", err
				}
				return taskUID + "|" + depUID, nil
			},
		},
		{
			Name:   "task_checklist_items",
			Module: "todos",
			Refs: []RefSpec{
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks", Required: true},
			},
		},
		{
			Name:   "task_comments",
			Module: "todos",
			Refs: []RefSpec{
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks", Required: true},
			},
		},
		{
			Name:   "planner_blocks",
			Module: "planner",
			Refs: []RefSpec{
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks"},
			},
		},
		{
			Name:   "habits",
			Module: "habits",
			LocalOnly: []string{
				"reminder_fired_date",
			},
			InsertDefaults: map[string]any{
				"reminder_fired_date": "",
			},
		},
		{
			Name:   "habit_logs",
			Module: "habits",
			Refs: []RefSpec{
				{Column: "habit_id", Kind: RefForeignKey, Table: "habits", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				date := strings.TrimSpace(strVal(row["date"]))
				if date == "" {
					return "", nil
				}
				uid, err := resolve("habits", intVal(row["habit_id"]))
				if err != nil || uid == "" {
					return "", err
				}
				return uid + "|" + date, nil
			},
		},
		{
			Name:   "journal_entries",
			Module: "journal",
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				date := strings.TrimSpace(strVal(row["entry_date"]))
				if date == "" {
					return "", nil
				}
				return "journal|" + date, nil
			},
		},
		{
			Name:   "goals",
			Module: "goals",
		},
		{
			Name:   "goal_milestones",
			Module: "goals",
			Refs: []RefSpec{
				{Column: "goal_id", Kind: RefForeignKey, Table: "goals", Required: true},
			},
		},
		{
			Name:   "notebooks",
			Module: "notes",
		},
		{
			Name:   "note_templates",
			Module: "notes",
			CanSync: func(row map[string]any) bool {
				return intVal(row["built_in"]) == 0
			},
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				name := strings.TrimSpace(strVal(row["name"]))
				if name == "" {
					return "", nil
				}
				return strings.ToLower(name), nil
			},
		},
		{
			Name:   "notes",
			Module: "notes",
			Refs: []RefSpec{
				{Column: "notebook_id", Kind: RefForeignKey, Table: "notebooks", Nullable: true},
			},
		},
		{
			Name:   "note_links",
			Module: "notes",
			Refs: []RefSpec{
				{Column: "from_note_id", Kind: RefForeignKey, Table: "notes", Required: true},
				{Column: "to_note_id", Kind: RefForeignKey, Table: "notes", Nullable: true},
				{Column: "to_id", Kind: RefPolymorphic, ModuleColumn: "to_module"},
			},
		},
		{
			Name:   "brainstorm_cards",
			Module: "notes",
			Refs: []RefSpec{
				{Column: "note_id", Kind: RefForeignKey, Table: "notes", Required: true},
				{Column: "converted_to_id", Kind: RefPolymorphic, ModuleColumn: "converted_to_module"},
			},
		},
		{
			Name:   "bookmark_collections",
			Module: "bookmarks",
			Refs: []RefSpec{
				{Column: "parent_id", Kind: RefForeignKey, Table: "bookmark_collections", Nullable: true},
			},
		},
		{
			Name:   "bookmarks",
			Module: "bookmarks",
			Refs: []RefSpec{
				{Column: "collection_id", Kind: RefForeignKey, Table: "bookmark_collections", Nullable: true},
			},
		},
		{
			Name:   "bookmark_highlights",
			Module: "bookmarks",
			Refs: []RefSpec{
				{Column: "bookmark_id", Kind: RefForeignKey, Table: "bookmarks", Required: true},
			},
		},
		{
			Name:   "media_entries",
			Module: "media",
		},
		{
			Name:   "media_events",
			Module: "media",
			Refs: []RefSpec{
				{Column: "entry_id", Kind: RefForeignKey, Table: "media_entries", Required: true},
			},
		},
		{
			Name:   "skills",
			Module: "skills",
		},
		{
			Name:   "skill_logs",
			Module: "skills",
			Refs: []RefSpec{
				{Column: "skill_id", Kind: RefForeignKey, Table: "skills", Required: true},
			},
		},
		{
			Name:   "skill_goals",
			Module: "skills",
			Refs: []RefSpec{
				{Column: "skill_id", Kind: RefForeignKey, Table: "skills", Required: true},
			},
		},
		{
			Name:   "skill_resources",
			Module: "skills",
			Refs: []RefSpec{
				{Column: "skill_id", Kind: RefForeignKey, Table: "skills", Required: true},
			},
		},
		{
			Name:   "skill_certificates",
			Module: "skills",
			Refs: []RefSpec{
				{Column: "skill_id", Kind: RefForeignKey, Table: "skills", Required: true},
				{Column: "attachment_id", Kind: RefForeignKey, Table: "attachments"},
			},
		},
		{
			Name:   "ics_subscriptions",
			Module: "schedule",
			LocalOnly: []string{
				"etag", "last_synced_at", "last_error",
			},
			InsertDefaults: map[string]any{
				"etag": "", "last_synced_at": "", "last_error": "",
			},
			Refs: []RefSpec{
				{Column: "book_id", Kind: RefForeignKey, Table: "calendar_books", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				uid, err := resolve("calendar_books", intVal(row["book_id"]))
				if err != nil || uid == "" {
					return "", err
				}
				return uid, nil
			},
		},
		{
			Name:   "events",
			Module: "schedule",
			Refs: []RefSpec{
				{Column: "book_id", Kind: RefForeignKey, Table: "calendar_books", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				uid := strings.TrimSpace(strVal(row["uid"]))
				if uid == "" {
					return "", nil
				}
				bookUID, err := resolve("calendar_books", intVal(row["book_id"]))
				if err != nil || bookUID == "" {
					return "", err
				}
				return bookUID + "|" + uid, nil
			},
		},
		{
			Name:   "event_links",
			Module: "schedule",
			Refs: []RefSpec{
				{Column: "event_id", Kind: RefForeignKey, Table: "events", Required: true},
				{Column: "entity_id", Kind: RefPolymorphic, ModuleColumn: "module", Required: true},
			},
		},
		{
			Name:   "clients",
			Module: "business",
		},
		{
			Name:   "recurring_money_rules",
			Module: "business",
			LocalOnly: []string{
				"reminder_fired_for",
			},
			InsertDefaults: map[string]any{
				"reminder_fired_for": "",
			},
			Refs: []RefSpec{
				{Column: "category_id", Kind: RefForeignKey, Table: "money_categories", Nullable: true},
				{Column: "client_id", Kind: RefForeignKey, Table: "clients", Nullable: true},
			},
		},
		{
			Name:   "subscription_price_history",
			Module: "business",
			Refs: []RefSpec{
				{Column: "rule_id", Kind: RefForeignKey, Table: "recurring_money_rules", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				ruleUID, err := resolve("recurring_money_rules", intVal(row["rule_id"]))
				if err != nil || ruleUID == "" {
					return "", err
				}
				parts := []string{
					ruleUID,
					strings.TrimSpace(strVal(row["changed_at"])),
					strVal(row["old_amount"]),
					strVal(row["new_amount"]),
					strings.TrimSpace(strVal(row["old_frequency"])),
					strings.TrimSpace(strVal(row["new_frequency"])),
				}
				return strings.Join(parts, "|"), nil
			},
		},
		{
			Name:   "deals",
			Module: "business",
			Refs: []RefSpec{
				{Column: "client_id", Kind: RefForeignKey, Table: "clients", Nullable: true},
				{Column: "stage_id", Kind: RefForeignKey, Table: "deal_stages", Required: true},
			},
		},
		{
			Name:   "products",
			Module: "business",
		},
		{
			Name:   "invoices",
			Module: "business",
			Refs: []RefSpec{
				{Column: "client_id", Kind: RefForeignKey, Table: "clients", Nullable: true},
			},
		},
		{
			Name:   "invoice_items",
			Module: "business",
			Refs: []RefSpec{
				{Column: "invoice_id", Kind: RefForeignKey, Table: "invoices", Required: true},
				{Column: "product_id", Kind: RefForeignKey, Table: "products"},
			},
		},
		{
			Name:   "payments",
			Module: "business",
			Refs: []RefSpec{
				{Column: "invoice_id", Kind: RefForeignKey, Table: "invoices", Required: true},
			},
		},
		{
			Name:   "money_entries",
			Module: "business",
			Refs: []RefSpec{
				{Column: "category_id", Kind: RefForeignKey, Table: "money_categories", Nullable: true},
				{Column: "client_id", Kind: RefForeignKey, Table: "clients", Nullable: true},
				{Column: "project_id", Kind: RefForeignKey, Table: "projects"},
				{Column: "receipt_id", Kind: RefForeignKey, Table: "attachments"},
				{Column: "recurring_rule_id", Kind: RefForeignKey, Table: "recurring_money_rules"},
			},
		},
		{
			Name:   "time_entries",
			Module: "business",
			Refs: []RefSpec{
				{Column: "client_id", Kind: RefForeignKey, Table: "clients", Nullable: true},
				{Column: "project_id", Kind: RefForeignKey, Table: "projects"},
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks"},
			},
		},
		{
			Name:   "focus_sessions",
			Module: "focus",
			// Only finished sessions replicate. A running/paused session copied
			// to another device would be auto-completed by that device's ticker
			// too, creating a duplicate Business time entry / habit check-in.
			// The device that actually ran the timer owns those side effects;
			// finished sessions carry their refs so history syncs safely.
			CanSync: func(row map[string]any) bool {
				return focusStateSyncable(strVal(row["state"]))
			},
			LocalOnly: []string{
				"break_fired_at",
			},
			InsertDefaults: map[string]any{
				"break_fired_at": "",
			},
			Refs: []RefSpec{
				{Column: "task_id", Kind: RefForeignKey, Table: "tasks"},
				{Column: "project_id", Kind: RefForeignKey, Table: "projects"},
				{Column: "planner_block_id", Kind: RefForeignKey, Table: "planner_blocks"},
				{Column: "habit_id", Kind: RefForeignKey, Table: "habits"},
				{Column: "time_entry_id", Kind: RefForeignKey, Table: "time_entries"},
			},
		},
		{
			Name:   "ai_providers",
			Module: "ai",
			LocalOnly: []string{
				"key_ref",
			},
			InsertDefaults: map[string]any{
				"key_ref": "",
			},
		},
		{
			Name:   "ai_models",
			Module: "ai",
			Refs: []RefSpec{
				{Column: "provider_id", Kind: RefForeignKey, Table: "ai_providers", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				modelID := strings.TrimSpace(strVal(row["model_id"]))
				if modelID == "" {
					return "", nil
				}
				uid, err := resolve("ai_providers", intVal(row["provider_id"]))
				if err != nil || uid == "" {
					return "", err
				}
				return uid + "|" + modelID, nil
			},
		},
		{
			Name:   "ai_chat_sessions",
			Module: "ai",
			Refs: []RefSpec{
				{Column: "provider_id", Kind: RefForeignKey, Table: "ai_providers"},
			},
		},
		{
			Name:   "ai_chat_messages",
			Module: "ai",
			Refs: []RefSpec{
				{Column: "session_id", Kind: RefForeignKey, Table: "ai_chat_sessions", Required: true},
			},
		},
		{
			Name:   "ai_automations",
			Module: "ai",
			Refs: []RefSpec{
				{Column: "provider_id", Kind: RefForeignKey, Table: "ai_providers"},
			},
		},
		{
			Name:   "ai_automation_runs",
			Module: "ai",
			Refs: []RefSpec{
				{Column: "automation_id", Kind: RefForeignKey, Table: "ai_automations", Required: true},
			},
		},
		{
			Name:   "mcp_servers",
			Module: "mcp",
			LocalOnly: []string{
				"env_json", "headers_json",
			},
			InsertDefaults: map[string]any{
				"env_json": "{}", "headers_json": "{}",
			},
		},
		{
			Name:   "mcp_server_tools",
			Module: "mcp",
			Refs: []RefSpec{
				{Column: "server_id", Kind: RefForeignKey, Table: "mcp_servers", Required: true},
			},
			Natural: func(row map[string]any, resolve uidResolver) (string, error) {
				tool := strings.TrimSpace(strVal(row["tool_name"]))
				if tool == "" {
					return "", nil
				}
				uid, err := resolve("mcp_servers", intVal(row["server_id"]))
				if err != nil || uid == "" {
					return "", err
				}
				return uid + "|" + tool, nil
			},
		},
		{
			Name:   "reports",
			Module: "analysis",
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				kind := strings.TrimSpace(strVal(row["kind"]))
				start := strings.TrimSpace(strVal(row["period_start"]))
				if kind == "" || start == "" {
					return "", nil
				}
				return kind + "|" + start, nil
			},
		},
		{
			Name:   "weekly_reviews",
			Module: "analysis",
			Refs: []RefSpec{
				{Column: "report_id", Kind: RefForeignKey, Table: "reports"},
			},
			Natural: func(row map[string]any, _ uidResolver) (string, error) {
				ws := strings.TrimSpace(strVal(row["week_start"]))
				if ws == "" {
					return "", nil
				}
				return "weekly|" + ws, nil
			},
		},
		{
			Name:   "whiteboards",
			Module: "whiteboards",
		},
		{
			Name:   "whiteboard_nodes",
			Module: "whiteboards",
			Refs: []RefSpec{
				{Column: "board_id", Kind: RefForeignKey, Table: "whiteboards", Required: true},
				{Column: "linked_id", Kind: RefPolymorphic, ModuleColumn: "linked_module"},
			},
		},
		{
			Name:   "whiteboard_edges",
			Module: "whiteboards",
			Refs: []RefSpec{
				{Column: "board_id", Kind: RefForeignKey, Table: "whiteboards", Required: true},
				{Column: "from_node_id", Kind: RefForeignKey, Table: "whiteboard_nodes", Required: true},
				{Column: "to_node_id", Kind: RefForeignKey, Table: "whiteboard_nodes", Required: true},
			},
		},
		tagLinksSpec,
		{
			Name:   "attachments",
			Module: "",
			LocalOnly: []string{
				"stored_name",
			},
			InsertDefaults: map[string]any{
				"stored_name": "",
			},
			Refs: []RefSpec{
				{Column: "owner_id", Kind: RefPolymorphic, ModuleColumn: "owner_module"},
			},
		},
	}
	return specs
}

func naturalLower(column string) func(map[string]any, uidResolver) (string, error) {
	return func(row map[string]any, _ uidResolver) (string, error) {
		v := strings.ToLower(strings.TrimSpace(strVal(row[column])))
		if v == "" {
			return "", nil
		}
		return v, nil
	}
}

// focusStateSyncable reports whether a focus session state may replicate.
// Running/paused sessions stay device-local so another device's ticker cannot
// complete the same session and duplicate time/habit/planner side effects.
func focusStateSyncable(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "completed", "cancelled":
		return true
	default:
		return false
	}
}

func strVal(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return ""
	}
}

func intVal(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case int32:
		return int64(t)
	case float64:
		return int64(t)
	case float32:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	case []byte:
		n, _ := strconv.ParseInt(strings.TrimSpace(string(t)), 10, 64)
		return n
	default:
		return 0
	}
}

func isSyncableSettingKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" || len(k) > 128 {
		return false
	}
	if strings.HasPrefix(k, "backup_") || strings.HasPrefix(k, "sync_") {
		return false
	}
	if k == "mcp_port" {
		return false
	}
	// Provider selection settings hold local ai_providers row ids; those ids
	// differ per device, so syncing the raw number could silently select the
	// wrong provider on another device.
	switch k {
	case "ai_embedding_provider_id", "ai_transcription_provider_id":
		return false
	}
	for _, bad := range []string{"token", "secret", "password", "api_key", "apikey", "private_key", "credential"} {
		if strings.Contains(k, bad) {
			return false
		}
	}
	return !(strings.HasSuffix(k, "_key") || k == "key")
}

func validUID(uid string) bool {
	if len(uid) < 8 || len(uid) > 64 {
		return false
	}
	for _, r := range uid {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		if r >= 'A' && r <= 'Z' {
			continue
		}
		return false
	}
	return true
}

// spaceObjectKey returns the provider object key for one synced row. Keys are
// scoped by the derived space id so different Sync Keys (and old abandoned
// spaces) can safely share the same provider project without collisions.
func spaceObjectKey(spaceID, table, uid string) string {
	return spaceID + "/" + table + "/" + uid
}

func parseObjectKey(spaceID, key string) (table, uid string, err error) {
	prefix := spaceID + "/"
	if !strings.HasPrefix(key, prefix) {
		return "", "", errors.New("sync object is outside this sync space")
	}
	rest := strings.TrimPrefix(key, prefix)
	i := strings.IndexByte(rest, '/')
	if i <= 0 || i == len(rest)-1 || strings.Contains(rest[i+1:], "/") {
		return "", "", errors.New("invalid sync object key")
	}
	table, uid = rest[:i], rest[i+1:]
	if specFor(table) == nil {
		return "", "", errors.New("unsupported sync table")
	}
	if !validUID(uid) {
		return "", "", errors.New("invalid sync object id")
	}
	return table, uid, nil
}
