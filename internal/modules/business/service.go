package business

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout = "2006-01-02"
	timeLayout = "15:04"
	maxName    = 200
	maxNotes   = 50000
	maxURLLen  = 2000
)

// Service owns the business module: clients, deals, products, invoices,
// payments, money entries, time tracking and the overview.
type Service struct {
	db              *store.Store
	dir             Directory
	dataDir         string
	attachDir       string
	fetchAttachment func(int64) error

	/*
		Budgets, recurring money rules, bill reminders and budget alerts.
	*/
	recurringMu       sync.Mutex
	bgMu              sync.Mutex
	bgCancel          context.CancelFunc
	bgDone            chan struct{}
	billReminderMu    sync.Mutex
	billReminderHook  func(BillReminder)
	budgetAlertMu     sync.Mutex
	budgetAlertHook   func(BudgetAlert)
	budgetAlertCheckMu sync.Mutex
}

// NewService builds the business service. dataDir is Persona's data folder;
// receipts live under <dataDir>/attachments/business.
func NewService(st *store.Store, dataDir string) *Service {
	return &Service{
		db:        st,
		dataDir:   dataDir,
		attachDir: filepath.Join(dataDir, "attachments"),
	}
}

// SetDirectory wires label lookups for soft project and task links.
func (s *Service) SetDirectory(d Directory) { s.dir = d }

// SetAttachmentFetcher wires Cloud Sync so missing receipt files (synced
// metadata placeholders) can be downloaded on demand before preview.
func (s *Service) SetAttachmentFetcher(fn func(int64) error) { s.fetchAttachment = fn }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func todayStr() string { return time.Now().Format(dateLayout) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func nonNegativeID(id int64) int64 {
	if id < 0 {
		return 0
	}
	return id
}

func escapeLikePattern(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

func validHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") {
		return false
	}
	rest := c[1:]
	if len(rest) != 3 && len(rest) != 6 {
		return false
	}
	for _, r := range rest {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func validDate(raw string) bool {
	if raw == "" {
		return true
	}
	_, err := time.Parse(dateLayout, raw)
	return err == nil
}

func normOptionalDate(raw, field string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !validDate(raw) {
		return "", fmt.Errorf("%s must use YYYY-MM-DD", field)
	}
	return raw, nil
}

func normRequiredDate(raw, field, fallback string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = fallback
	}
	if !validDate(raw) || raw == "" {
		return "", fmt.Errorf("%s must use YYYY-MM-DD", field)
	}
	return raw, nil
}

func normName(raw, label string, max int) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%s is required", label)
	}
	if utf8.RuneCountInString(raw) > max {
		return "", fmt.Errorf("%s is too long", label)
	}
	return raw, nil
}

func normText(raw string, max int, label string) (string, error) {
	raw = strings.TrimSpace(raw)
	if max > 0 && utf8.RuneCountInString(raw) > max {
		return "", fmt.Errorf("%s is too long", label)
	}
	return raw, nil
}

// --- Clients ---

const clientSelect = `SELECT c.id, c.name, c.company, c.email, c.phone, c.website, c.address, c.kind, c.status,
	c.notes_md, c.created_at, c.updated_at,
	(SELECT COUNT(*) FROM deals d WHERE d.client_id = c.id),
	(SELECT COUNT(*) FROM invoices i WHERE i.client_id = c.id)
	FROM clients c`

func scanClient(sc interface{ Scan(dest ...any) error }) (Client, error) {
	var c Client
	err := sc.Scan(&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Website, &c.Address, &c.Kind, &c.Status,
		&c.NotesMD, &c.CreatedAt, &c.UpdatedAt, &c.DealCount, &c.InvoiceCount)
	c.Tags = []string{}
	return c, err
}

func normalizeClientInput(in ClientInput) (ClientInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "client name", maxName); err != nil {
		return in, err
	}
	if in.Company, err = normText(in.Company, maxName, "company"); err != nil {
		return in, err
	}
	if in.Email, err = normText(in.Email, 320, "email"); err != nil {
		return in, err
	}
	if in.Phone, err = normText(in.Phone, 80, "phone"); err != nil {
		return in, err
	}
	if in.Website, err = normText(in.Website, maxURLLen, "website"); err != nil {
		return in, err
	}
	if in.Address, err = normText(in.Address, 500, "address"); err != nil {
		return in, err
	}
	if in.NotesMD, err = normText(in.NotesMD, maxNotes, "notes"); err != nil {
		return in, err
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "person"
	}
	if in.Kind != "person" && in.Kind != "company" {
		return in, errors.New("client kind must be person or company")
	}
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "lead"
	}
	switch in.Status {
	case "lead", "active", "inactive":
	default:
		return in, errors.New("client status must be lead, active or inactive")
	}
	return in, nil
}

// GetClient returns one client with tags.
func (s *Service) GetClient(id int64) (Client, error) {
	if id <= 0 {
		return Client{}, errors.New("client not found")
	}
	c, err := scanClient(s.db.DB().QueryRow(clientSelect+` WHERE c.id = ?`, id))
	if err == sql.ErrNoRows {
		return Client{}, errors.New("client not found")
	}
	if err != nil {
		return Client{}, err
	}
	c.Tags, err = store.EntityTags(s.db.DB(), "business_clients", id)
	if err != nil {
		return Client{}, err
	}
	return c, nil
}

// ListClients returns clients matching the filter.
func (s *Service) ListClients(filter ClientFilter) ([]Client, error) {
	where := []string{"1=1"}
	args := []any{}
	if st := strings.ToLower(strings.TrimSpace(filter.Status)); st != "" {
		where = append(where, "c.status = ?")
		args = append(args, st)
	}
	if kind := strings.ToLower(strings.TrimSpace(filter.Kind)); kind != "" {
		where = append(where, "c.kind = ?")
		args = append(args, kind)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(c.name LIKE ? OR c.company LIKE ? OR c.email LIKE ? OR c.notes_md LIKE ?)")
		args = append(args, like, like, like, like)
	}
	rows, err := s.db.DB().Query(clientSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY c.name COLLATE NOCASE, c.id", args...)
	if err != nil {
		return nil, err
	}
	out := []Client{}
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	tags, err := store.EntityTagsForModule(s.db.DB(), "business_clients")
	if err != nil {
		return nil, err
	}
	for i := range out {
		if t, ok := tags[out[i].ID]; ok {
			out[i].Tags = t
		}
	}
	return out, nil
}

// CreateClient creates a client.
func (s *Service) CreateClient(in ClientInput) (Client, error) {
	in.ID = 0
	in, err := normalizeClientInput(in)
	if err != nil {
		return Client{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Client{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO clients(name, company, email, phone, website, address, kind, status, notes_md, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Company, in.Email, in.Phone, in.Website, in.Address, in.Kind, in.Status, in.NotesMD, now, now,
	)
	if err != nil {
		return Client{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Client{}, err
	}
	if err := store.SetEntityTags(tx, "business_clients", id, in.Tags); err != nil {
		return Client{}, err
	}
	if err := store.LogActivity(tx, "business_clients", id, "created", "Client created: "+in.Name, "user"); err != nil {
		return Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	return s.GetClient(id)
}

// UpdateClient edits a client.
func (s *Service) UpdateClient(in ClientInput) (Client, error) {
	if in.ID <= 0 {
		return Client{}, errors.New("client is required")
	}
	if _, err := s.GetClient(in.ID); err != nil {
		return Client{}, err
	}
	in, err := normalizeClientInput(in)
	if err != nil {
		return Client{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Client{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE clients SET name = ?, company = ?, email = ?, phone = ?, website = ?, address = ?, kind = ?,
		 status = ?, notes_md = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Company, in.Email, in.Phone, in.Website, in.Address, in.Kind, in.Status, in.NotesMD, nowRFC(), in.ID,
	); err != nil {
		return Client{}, err
	}
	if err := store.SetEntityTags(tx, "business_clients", in.ID, in.Tags); err != nil {
		return Client{}, err
	}
	if err := store.LogActivity(tx, "business_clients", in.ID, "updated", "Client updated: "+in.Name, "user"); err != nil {
		return Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	return s.GetClient(in.ID)
}

// DeleteClient removes a client. Deals, invoices, money and time entries keep
// their records and lose the client link.
func (s *Service) DeleteClient(id int64) error {
	c, err := s.GetClient(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM clients WHERE id = ?`, id); err != nil {
		return err
	}
	if err := store.DeleteEntityTags(tx, "business_clients", id); err != nil {
		return err
	}
	_ = store.LogActivity(tx, "business_clients", id, "deleted", "Client deleted: "+c.Name, "user")
	return tx.Commit()
}

// --- Deal stages ---

const stageSelect = `SELECT st.id, st.name, st.position, st.is_won, st.is_lost,
	(SELECT COUNT(*) FROM deals d WHERE d.stage_id = st.id),
	(SELECT COALESCE(SUM(d.value), 0) FROM deals d WHERE d.stage_id = st.id)
	FROM deal_stages st`

func scanStage(sc interface{ Scan(dest ...any) error }) (DealStage, error) {
	var st DealStage
	var won, lost int
	err := sc.Scan(&st.ID, &st.Name, &st.Position, &won, &lost, &st.DealCount, &st.DealValue)
	st.IsWon = won != 0
	st.IsLost = lost != 0
	return st, err
}

// ListDealStages returns pipeline stages in order.
func (s *Service) ListDealStages() ([]DealStage, error) {
	rows, err := s.db.DB().Query(stageSelect + ` ORDER BY st.position, st.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DealStage{}
	for rows.Next() {
		st, err := scanStage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) getStage(id int64) (DealStage, error) {
	if id <= 0 {
		return DealStage{}, errors.New("stage not found")
	}
	st, err := scanStage(s.db.DB().QueryRow(stageSelect+` WHERE st.id = ?`, id))
	if err == sql.ErrNoRows {
		return DealStage{}, errors.New("stage not found")
	}
	return st, err
}

func normalizeStageInput(in DealStageInput) (DealStageInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "stage name", maxName); err != nil {
		return in, err
	}
	if in.IsWon && in.IsLost {
		return in, errors.New("a stage cannot be both won and lost")
	}
	return in, nil
}

// CreateDealStage adds a pipeline stage at the end.
func (s *Service) CreateDealStage(in DealStageInput) (DealStage, error) {
	in.ID = 0
	in, err := normalizeStageInput(in)
	if err != nil {
		return DealStage{}, err
	}
	var pos int
	if err := s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM deal_stages`).Scan(&pos); err != nil {
		return DealStage{}, err
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO deal_stages(name, position, is_won, is_lost) VALUES(?, ?, ?, ?)`,
		in.Name, pos, boolInt(in.IsWon), boolInt(in.IsLost),
	)
	if err != nil {
		return DealStage{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return DealStage{}, err
	}
	return s.getStage(id)
}

// UpdateDealStage renames a stage or changes its won/lost flag.
func (s *Service) UpdateDealStage(in DealStageInput) (DealStage, error) {
	if in.ID <= 0 {
		return DealStage{}, errors.New("stage is required")
	}
	if _, err := s.getStage(in.ID); err != nil {
		return DealStage{}, err
	}
	in, err := normalizeStageInput(in)
	if err != nil {
		return DealStage{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE deal_stages SET name = ?, is_won = ?, is_lost = ? WHERE id = ?`,
		in.Name, boolInt(in.IsWon), boolInt(in.IsLost), in.ID,
	); err != nil {
		return DealStage{}, err
	}
	return s.getStage(in.ID)
}

// MoveDealStage moves a stage to a new index (0 = first).
func (s *Service) MoveDealStage(id int64, position int) error {
	if _, err := s.getStage(id); err != nil {
		return err
	}
	stages, err := s.ListDealStages()
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(stages))
	for _, st := range stages {
		if st.ID != id {
			ids = append(ids, st.ID)
		}
	}
	if position < 0 {
		position = 0
	}
	if position > len(ids) {
		position = len(ids)
	}
	order := make([]int64, 0, len(ids)+1)
	order = append(order, ids[:position]...)
	order = append(order, id)
	order = append(order, ids[position:]...)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, sid := range order {
		if _, err := tx.Exec(`UPDATE deal_stages SET position = ? WHERE id = ?`, i, sid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteDealStage removes a stage. Stages that still hold deals cannot be
// deleted; the last remaining stage cannot be deleted.
func (s *Service) DeleteDealStage(id int64) error {
	st, err := s.getStage(id)
	if err != nil {
		return err
	}
	if st.DealCount > 0 {
		return errors.New("move or delete the deals in this stage first")
	}
	var count int
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM deal_stages`).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return errors.New("the pipeline needs at least one stage")
	}
	_, err = s.db.DB().Exec(`DELETE FROM deal_stages WHERE id = ?`, id)
	return err
}

// --- Deals ---

const dealSelect = `SELECT d.id, d.title, COALESCE(d.client_id, 0), COALESCE(cl.name, ''), d.stage_id, st.name,
	d.value, d.probability, d.expected_close_date, d.notes_md, d.position, st.is_won, st.is_lost, d.created_at, d.updated_at
	FROM deals d JOIN deal_stages st ON st.id = d.stage_id LEFT JOIN clients cl ON cl.id = d.client_id`

func dealStatus(isWon, isLost bool) string {
	if isWon {
		return "won"
	}
	if isLost {
		return "lost"
	}
	return "open"
}

func scanDeal(sc interface{ Scan(dest ...any) error }) (Deal, error) {
	var d Deal
	var won, lost int
	err := sc.Scan(&d.ID, &d.Title, &d.ClientID, &d.ClientName, &d.StageID, &d.StageName,
		&d.Value, &d.Probability, &d.ExpectedCloseDate, &d.NotesMD, &d.Position, &won, &lost, &d.CreatedAt, &d.UpdatedAt)
	d.Status = dealStatus(won != 0, lost != 0)
	return d, err
}

func normalizeDealInput(in DealInput) (DealInput, error) {
	var err error
	if in.Title, err = normName(in.Title, "deal title", maxName); err != nil {
		return in, err
	}
	if in.NotesMD, err = normText(in.NotesMD, maxNotes, "notes"); err != nil {
		return in, err
	}
	if in.ExpectedCloseDate, err = normOptionalDate(in.ExpectedCloseDate, "expected close date"); err != nil {
		return in, err
	}
	if math.IsNaN(in.Value) || math.IsInf(in.Value, 0) || in.Value < 0 {
		return in, errors.New("deal value must be zero or more")
	}
	in.Value = round2(in.Value)
	if in.Probability < 0 || in.Probability > 100 {
		return in, errors.New("probability must be between 0 and 100")
	}
	return in, nil
}

// GetDeal returns one deal.
func (s *Service) GetDeal(id int64) (Deal, error) {
	if id <= 0 {
		return Deal{}, errors.New("deal not found")
	}
	d, err := scanDeal(s.db.DB().QueryRow(dealSelect+` WHERE d.id = ?`, id))
	if err == sql.ErrNoRows {
		return Deal{}, errors.New("deal not found")
	}
	return d, err
}

func (s *Service) checkClient(id int64) error {
	if id <= 0 {
		return nil
	}
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM clients WHERE id = ?`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return errors.New("client not found")
	}
	return err
}

// ListDeals returns deals in pipeline order.
func (s *Service) ListDeals(filter DealFilter) ([]Deal, error) {
	where := []string{"1=1"}
	args := []any{}
	if filter.StageID > 0 {
		where = append(where, "d.stage_id = ?")
		args = append(args, filter.StageID)
	}
	if filter.ClientID > 0 {
		where = append(where, "d.client_id = ?")
		args = append(args, filter.ClientID)
	}
	switch strings.ToLower(strings.TrimSpace(filter.Status)) {
	case "open":
		where = append(where, "st.is_won = 0 AND st.is_lost = 0")
	case "won":
		where = append(where, "st.is_won = 1")
	case "lost":
		where = append(where, "st.is_lost = 1")
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(d.title LIKE ? OR d.notes_md LIKE ? OR COALESCE(cl.name, '') LIKE ?)")
		args = append(args, like, like, like)
	}
	rows, err := s.db.DB().Query(dealSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY st.position, d.position, d.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deal{}
	for rows.Next() {
		d, err := scanDeal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CreateDeal creates a deal at the top of its stage (or the first stage).
func (s *Service) CreateDeal(in DealInput) (Deal, error) {
	in.ID = 0
	in, err := normalizeDealInput(in)
	if err != nil {
		return Deal{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return Deal{}, err
	}
	if in.StageID <= 0 {
		var first int64
		err := s.db.DB().QueryRow(`SELECT id FROM deal_stages ORDER BY position, id LIMIT 1`).Scan(&first)
		if err == sql.ErrNoRows {
			return Deal{}, errors.New("the pipeline has no stages")
		}
		if err != nil {
			return Deal{}, err
		}
		in.StageID = first
	}
	if _, err := s.getStage(in.StageID); err != nil {
		return Deal{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Deal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var pos int
	if err := tx.QueryRow(`SELECT COALESCE(MIN(position) - 1, 0) FROM deals WHERE stage_id = ?`, in.StageID).Scan(&pos); err != nil {
		return Deal{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO deals(title, client_id, stage_id, value, probability, expected_close_date, notes_md, position, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Title, nullID(in.ClientID), in.StageID, in.Value, in.Probability, in.ExpectedCloseDate, in.NotesMD, pos, now, now,
	)
	if err != nil {
		return Deal{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Deal{}, err
	}
	if err := store.LogActivity(tx, "business_deals", id, "created", "Deal created: "+in.Title, "user"); err != nil {
		return Deal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Deal{}, err
	}
	return s.GetDeal(id)
}

// UpdateDeal edits a deal. Moving to another stage puts it at the top there.
func (s *Service) UpdateDeal(in DealInput) (Deal, error) {
	if in.ID <= 0 {
		return Deal{}, errors.New("deal is required")
	}
	cur, err := s.GetDeal(in.ID)
	if err != nil {
		return Deal{}, err
	}
	in, err = normalizeDealInput(in)
	if err != nil {
		return Deal{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return Deal{}, err
	}
	if in.StageID <= 0 {
		in.StageID = cur.StageID
	}
	if _, err := s.getStage(in.StageID); err != nil {
		return Deal{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Deal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	position := cur.Position
	if in.StageID != cur.StageID {
		if err := tx.QueryRow(`SELECT COALESCE(MIN(position) - 1, 0) FROM deals WHERE stage_id = ?`, in.StageID).Scan(&position); err != nil {
			return Deal{}, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE deals SET title = ?, client_id = ?, stage_id = ?, value = ?, probability = ?,
		 expected_close_date = ?, notes_md = ?, position = ?, updated_at = ? WHERE id = ?`,
		in.Title, nullID(in.ClientID), in.StageID, in.Value, in.Probability, in.ExpectedCloseDate, in.NotesMD, position, now, in.ID,
	); err != nil {
		return Deal{}, err
	}
	if err := store.LogActivity(tx, "business_deals", in.ID, "updated", "Deal updated: "+in.Title, "user"); err != nil {
		return Deal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Deal{}, err
	}
	return s.GetDeal(in.ID)
}

// DeleteDeal removes a deal and closes the gap in its stage.
func (s *Service) DeleteDeal(id int64) error {
	d, err := s.GetDeal(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM deals WHERE id = ?`, id); err != nil {
		return err
	}
	ids, err := stageDealIDs(tx, d.StageID, id)
	if err != nil {
		return err
	}
	for i, did := range ids {
		if _, err := tx.Exec(`UPDATE deals SET position = ? WHERE id = ?`, i, did); err != nil {
			return err
		}
	}
	_ = store.LogActivity(tx, "business_deals", id, "deleted", "Deal deleted: "+d.Title, "user")
	return tx.Commit()
}

func stageDealIDs(tx *sql.Tx, stageID, excludeID int64) ([]int64, error) {
	rows, err := tx.Query(`SELECT id FROM deals WHERE stage_id = ? AND id != ? ORDER BY position, id`, stageID, excludeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MoveDeal moves a deal to a stage at an index (0 = top).
func (s *Service) MoveDeal(id, stageID int64, position int) (Deal, error) {
	cur, err := s.GetDeal(id)
	if err != nil {
		return Deal{}, err
	}
	if stageID <= 0 {
		stageID = cur.StageID
	}
	if _, err := s.getStage(stageID); err != nil {
		return Deal{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Deal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	target, err := stageDealIDs(tx, stageID, id)
	if err != nil {
		return Deal{}, err
	}
	if position < 0 {
		position = 0
	}
	if position > len(target) {
		position = len(target)
	}
	order := make([]int64, 0, len(target)+1)
	order = append(order, target[:position]...)
	order = append(order, id)
	order = append(order, target[position:]...)
	if _, err := tx.Exec(`UPDATE deals SET stage_id = ?, updated_at = ? WHERE id = ?`, stageID, nowRFC(), id); err != nil {
		return Deal{}, err
	}
	for i, did := range order {
		if _, err := tx.Exec(`UPDATE deals SET position = ? WHERE id = ?`, i, did); err != nil {
			return Deal{}, err
		}
	}
	if cur.StageID != stageID {
		source, err := stageDealIDs(tx, cur.StageID, id)
		if err != nil {
			return Deal{}, err
		}
		for i, did := range source {
			if _, err := tx.Exec(`UPDATE deals SET position = ? WHERE id = ?`, i, did); err != nil {
				return Deal{}, err
			}
		}
	}
	if err := store.LogActivity(tx, "business_deals", id, "moved", "Deal moved: "+cur.Title, "user"); err != nil {
		return Deal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Deal{}, err
	}
	return s.GetDeal(id)
}

// --- Products ---

const productSelect = `SELECT id, name, description, price, unit, active, created_at, updated_at FROM products`

func scanProduct(sc interface{ Scan(dest ...any) error }) (Product, error) {
	var p Product
	var active int
	err := sc.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.Unit, &active, &p.CreatedAt, &p.UpdatedAt)
	p.Active = active != 0
	return p, err
}

func normalizeProductInput(in ProductInput) (ProductInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "product name", maxName); err != nil {
		return in, err
	}
	if in.Description, err = normText(in.Description, 5000, "description"); err != nil {
		return in, err
	}
	if in.Unit, err = normText(in.Unit, 40, "unit"); err != nil {
		return in, err
	}
	if in.Unit == "" {
		in.Unit = "unit"
	}
	if math.IsNaN(in.Price) || math.IsInf(in.Price, 0) || in.Price < 0 {
		return in, errors.New("price must be zero or more")
	}
	in.Price = round2(in.Price)
	return in, nil
}

// ListProducts returns products.
func (s *Service) ListProducts(filter ProductFilter) ([]Product, error) {
	where := []string{"1=1"}
	args := []any{}
	if !filter.IncludeInactive {
		where = append(where, "active = 1")
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(name LIKE ? OR description LIKE ?)")
		args = append(args, like, like)
	}
	rows, err := s.db.DB().Query(productSelect + " WHERE " + strings.Join(where, " AND ") + ` ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProduct returns one product.
func (s *Service) GetProduct(id int64) (Product, error) {
	if id <= 0 {
		return Product{}, errors.New("product not found")
	}
	p, err := scanProduct(s.db.DB().QueryRow(productSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Product{}, errors.New("product not found")
	}
	return p, err
}

// CreateProduct adds a product or service.
func (s *Service) CreateProduct(in ProductInput) (Product, error) {
	in.ID = 0
	in, err := normalizeProductInput(in)
	if err != nil {
		return Product{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO products(name, description, price, unit, active, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Description, in.Price, in.Unit, boolInt(in.Active), now, now,
	)
	if err != nil {
		return Product{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Product{}, err
	}
	return s.GetProduct(id)
}

// UpdateProduct edits a product.
func (s *Service) UpdateProduct(in ProductInput) (Product, error) {
	if in.ID <= 0 {
		return Product{}, errors.New("product is required")
	}
	if _, err := s.GetProduct(in.ID); err != nil {
		return Product{}, err
	}
	in, err := normalizeProductInput(in)
	if err != nil {
		return Product{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE products SET name = ?, description = ?, price = ?, unit = ?, active = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Description, in.Price, in.Unit, boolInt(in.Active), nowRFC(), in.ID,
	); err != nil {
		return Product{}, err
	}
	return s.GetProduct(in.ID)
}

// DeleteProduct removes a product. Invoice lines keep their description.
func (s *Service) DeleteProduct(id int64) error {
	if _, err := s.GetProduct(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM products WHERE id = ?`, id)
	return err
}
