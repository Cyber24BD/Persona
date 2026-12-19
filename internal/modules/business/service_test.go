package business

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/store"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st, dir)
	reg := modules.NewRegistry(NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return svc, dir
}

type stubDirectory struct {
	projects map[int64]string
	tasks    map[int64]string
}

func (d stubDirectory) ProjectName(id int64) (string, bool) {
	name, ok := d.projects[id]
	return name, ok
}

func (d stubDirectory) TaskTitle(id int64) (string, bool) {
	title, ok := d.tasks[id]
	return title, ok
}

func TestClientsAndStages(t *testing.T) {
	svc, _ := newTestService(t)

	if _, err := svc.CreateClient(ClientInput{Name: "  "}); err == nil {
		t.Fatal("expected empty client name to fail")
	}
	if _, err := svc.CreateClient(ClientInput{Name: "X", Kind: "robot"}); err == nil {
		t.Fatal("expected bad kind to fail")
	}
	c, err := svc.CreateClient(ClientInput{
		Name: "Acme Studio", Company: "Acme", Email: "hi@acme.test", Kind: "company", Status: "active",
		Tags: []string{"design", "design", "vip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Acme Studio" || c.Kind != "company" || c.Status != "active" || len(c.Tags) != 2 {
		t.Fatalf("unexpected client: %+v", c)
	}
	upd, err := svc.UpdateClient(ClientInput{ID: c.ID, Name: "Acme Studio Ltd", Status: "inactive", Tags: []string{"vip"}})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "Acme Studio Ltd" || upd.Status != "inactive" || len(upd.Tags) != 1 {
		t.Fatalf("update failed: %+v", upd)
	}
	list, err := svc.ListClients(ClientFilter{Status: "inactive", Search: "acme"})
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 filtered client, got %d (%v)", len(list), err)
	}

	stages, err := svc.ListDealStages()
	if err != nil {
		t.Fatal(err)
	}
	if len(stages) != 6 || stages[0].Name != "Lead" || !stages[4].IsWon || !stages[5].IsLost {
		t.Fatalf("unexpected seeded stages: %+v", stages)
	}
	if _, err := svc.CreateDealStage(DealStageInput{Name: "Both", IsWon: true, IsLost: true}); err == nil {
		t.Fatal("expected won+lost stage to fail")
	}
	extra, err := svc.CreateDealStage(DealStageInput{Name: "On Hold"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveDealStage(extra.ID, 1); err != nil {
		t.Fatal(err)
	}
	stages, _ = svc.ListDealStages()
	if stages[1].ID != extra.ID {
		t.Fatalf("expected On Hold at index 1, got %+v", stages)
	}
	if err := svc.DeleteDealStage(stages[0].ID); err != nil {
		t.Fatalf("empty stage delete should work: %v", err)
	}
	if err := svc.DeleteClient(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetClient(c.ID); err == nil {
		t.Fatal("expected deleted client to be missing")
	}
}

func TestDealsPipeline(t *testing.T) {
	svc, _ := newTestService(t)
	client, err := svc.CreateClient(ClientInput{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	stages, _ := svc.ListDealStages()
	lead, proposal, won := stages[0], stages[2], stages[4]

	if _, err := svc.CreateDeal(DealInput{Title: "X", Probability: 120}); err == nil {
		t.Fatal("expected probability over 100 to fail")
	}
	if _, err := svc.CreateDeal(DealInput{Title: "X", Value: -5}); err == nil {
		t.Fatal("expected negative value to fail")
	}
	d1, err := svc.CreateDeal(DealInput{Title: "Website", ClientID: client.ID, StageID: lead.ID, Value: 5000, Probability: 50, ExpectedCloseDate: "2026-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if d1.Status != "open" || d1.ClientName != "Acme" || d1.StageName != "Lead" || d1.Value != 5000 {
		t.Fatalf("unexpected deal: %+v", d1)
	}
	d2, err := svc.CreateDeal(DealInput{Title: "Branding", StageID: lead.ID, Value: 1000, Probability: 20})
	if err != nil {
		t.Fatal(err)
	}
	// Newest deal is at the top of its stage.
	list, _ := svc.ListDeals(DealFilter{StageID: lead.ID})
	if len(list) != 2 || list[0].ID != d2.ID {
		t.Fatalf("unexpected stage order: %+v", list)
	}
	if _, err := svc.MoveDeal(d1.ID, proposal.ID, 0); err != nil {
		t.Fatal(err)
	}
	moved, _ := svc.GetDeal(d1.ID)
	if moved.StageID != proposal.ID || moved.StageName != "Proposal" {
		t.Fatalf("move failed: %+v", moved)
	}
	if _, err := svc.UpdateDeal(DealInput{ID: d1.ID, Title: "Website v2", StageID: won.ID, Value: 6000, Probability: 100, ClientID: client.ID}); err != nil {
		t.Fatal(err)
	}
	wonDeal, _ := svc.GetDeal(d1.ID)
	if wonDeal.Status != "won" || wonDeal.Value != 6000 {
		t.Fatalf("expected won deal, got %+v", wonDeal)
	}
	if err := svc.DeleteDealStage(lead.ID); err == nil {
		t.Fatal("expected stage with deals to refuse delete")
	}
	if err := svc.DeleteDeal(d2.ID); err != nil {
		t.Fatal(err)
	}
	// Deleting the client clears the deal link but keeps the deal.
	if err := svc.DeleteClient(client.ID); err != nil {
		t.Fatal(err)
	}
	wonDeal, err = svc.GetDeal(d1.ID)
	if err != nil || wonDeal.ClientID != 0 || wonDeal.ClientName != "" {
		t.Fatalf("expected deal to survive client delete without link: %+v (%v)", wonDeal, err)
	}
}

func TestInvoicesPaymentsAndStatus(t *testing.T) {
	svc, _ := newTestService(t)
	client, err := svc.CreateClient(ClientInput{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	inv0, err := svc.CreateInvoice(InvoiceInput{ClientID: client.ID, Items: []InvoiceItemInput{{Description: "Work", Quantity: 0, UnitPrice: 100}}})
	if err != nil {
		t.Fatalf("expected zero quantity to be normalised to 1: %v", err)
	}
	if inv0.Items[0].Quantity != 1 || inv0.Number != "INV-2026-0001" {
		t.Fatalf("unexpected normalised invoice: %+v", inv0)
	}
	if err := svc.DeleteInvoice(inv0.ID); err != nil {
		t.Fatal(err)
	}
	inv, err := svc.CreateInvoice(InvoiceInput{
		ClientID:  client.ID,
		IssueDate: "2026-01-10",
		DueDate:   "2026-01-20",
		TaxPct:    10,
		Discount:  50,
		Items: []InvoiceItemInput{
			{Description: "Design", Quantity: 2, UnitPrice: 500},
			{Description: "Hosting", Quantity: 1, UnitPrice: 100},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != "INV-2026-0001" || inv.Status != "draft" {
		t.Fatalf("unexpected new invoice: %+v", inv)
	}
	if inv.Subtotal != 1100 || inv.Total != 1155 || inv.Balance != 1155 {
		t.Fatalf("bad totals: subtotal=%v total=%v balance=%v", inv.Subtotal, inv.Total, inv.Balance)
	}
	if _, err := svc.RecordPayment(PaymentInput{InvoiceID: inv.ID, Amount: 2000}); err == nil {
		t.Fatal("expected overpayment to fail")
	}
	// Sending the invoice makes it overdue because the due date is in the past.
	sent, err := svc.UpdateInvoice(InvoiceInput{
		ID: inv.ID, ClientID: client.ID, IssueDate: "2026-01-10", DueDate: "2020-01-20", Status: "sent", TaxPct: 10, Discount: 50,
		Items: invInputItems(inv.Items),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Status != "overdue" {
		t.Fatalf("expected overdue, got %s", sent.Status)
	}
	p1, err := svc.RecordPayment(PaymentInput{InvoiceID: inv.ID, Date: "2026-01-15", Amount: 500, Method: "bank"})
	if err != nil {
		t.Fatal(err)
	}
	inv, _ = svc.GetInvoice(inv.ID)
	if inv.Status != "partially_paid" || inv.Paid != 500 || inv.Balance != 655 {
		t.Fatalf("expected partially paid, got %+v", inv)
	}
	if _, err := svc.RecordPayment(PaymentInput{InvoiceID: inv.ID, Date: "2026-01-16", Amount: 655}); err != nil {
		t.Fatal(err)
	}
	inv, _ = svc.GetInvoice(inv.ID)
	if inv.Status != "paid" || inv.Balance != 0 {
		t.Fatalf("expected paid, got %+v", inv)
	}
	if err := svc.DeletePayment(p1.ID); err != nil {
		t.Fatal(err)
	}
	inv, _ = svc.GetInvoice(inv.ID)
	if inv.Status != "partially_paid" || inv.Paid != 655 {
		t.Fatalf("expected partial after deleting payment, got %+v", inv)
	}

	// Second invoice in the same year gets the next sequence number.
	inv2, err := svc.CreateInvoice(InvoiceInput{ClientID: client.ID, IssueDate: "2026-03-01", Items: []InvoiceItemInput{{Description: "Retainer", Quantity: 1, UnitPrice: 800}}})
	if err != nil {
		t.Fatal(err)
	}
	if inv2.Number != "INV-2026-0002" || inv2.DueDate != "2026-03-15" {
		t.Fatalf("unexpected second invoice: %+v", inv2)
	}
	if _, err := svc.RecordPayment(PaymentInput{InvoiceID: inv2.ID, Amount: 100}); err != nil {
		t.Fatal(err)
	}
	inv2, _ = svc.GetInvoice(inv2.ID)
	if inv2.Status != "partially_paid" {
		t.Fatalf("payment on draft should send it, got %s", inv2.Status)
	}
	// Unpaid filter returns sent/partial/overdue and skips paid and draft.
	unpaid, err := svc.ListInvoices(InvoiceFilter{Status: "unpaid"})
	if err != nil || len(unpaid) != 2 {
		t.Fatalf("expected 2 unpaid invoices, got %d (%v)", len(unpaid), err)
	}
	if err := svc.DeleteInvoice(inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetInvoice(inv.ID); err == nil {
		t.Fatal("expected deleted invoice to be missing")
	}
}

func invInputItems(items []InvoiceItem) []InvoiceItemInput {
	out := make([]InvoiceItemInput, 0, len(items))
	for _, it := range items {
		out = append(out, InvoiceItemInput{Description: it.Description, Quantity: it.Quantity, UnitPrice: it.UnitPrice, ProductID: it.ProductID})
	}
	return out
}

func TestProductsMoneyAndReceipts(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetDirectory(stubDirectory{projects: map[int64]string{7: "Website Redesign"}})

	p, err := svc.CreateProduct(ProductInput{Name: "Consulting", Price: 120.5, Unit: "hour", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Price != 120.5 || p.Unit != "hour" || !p.Active {
		t.Fatalf("unexpected product: %+v", p)
	}
	if _, err := svc.CreateProduct(ProductInput{Name: "Bad", Price: -1}); err == nil {
		t.Fatal("expected negative price to fail")
	}
	if _, err := svc.UpdateProduct(ProductInput{ID: p.ID, Name: "Consulting", Price: 130, Unit: "hour", Active: false}); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.ListProducts(ProductFilter{})
	if len(active) != 0 {
		t.Fatalf("inactive product should be hidden, got %+v", active)
	}
	all, _ := svc.ListProducts(ProductFilter{IncludeInactive: true})
	if len(all) != 1 {
		t.Fatalf("expected 1 product including inactive, got %d", len(all))
	}

	cat, err := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Salary", Color: "#157f52"})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := svc.CreateClient(ClientInput{Name: "Acme"})
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Kind: "gift", Amount: 10}); err == nil {
		t.Fatal("expected bad kind to fail")
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Kind: "income", Amount: 0}); err == nil {
		t.Fatal("expected zero amount to fail")
	}
	now := time.Now()
	month := now.Format("2006-01")
	inc, err := svc.CreateMoneyEntry(MoneyEntryInput{
		Date: month + "-05", Kind: "income", Amount: 3000, CategoryID: cat.ID, ClientID: client.ID, ProjectID: 7, AccountLabel: "Bank", NotesMD: "Invoice pay",
	})
	if err != nil {
		t.Fatal(err)
	}
	if inc.CategoryName != "Salary" || inc.ClientName != "Acme" || inc.ProjectName != "Website Redesign" {
		t.Fatalf("labels missing: %+v", inc)
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: month + "-06", Kind: "expense", Amount: 450.25, CategoryID: cat.ID}); err != nil {
		t.Fatal(err)
	}
	// Receipt attachment round trip.
	payload := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 test receipt"))
	withReceipt, err := svc.SetMoneyEntryReceipt(inc.ID, "receipt.pdf", "application/pdf", payload)
	if err != nil {
		t.Fatal(err)
	}
	if withReceipt.ReceiptID == 0 || withReceipt.ReceiptFileName != "receipt.pdf" || withReceipt.ReceiptMime != "application/pdf" {
		t.Fatalf("receipt not stored: %+v", withReceipt)
	}
	got, err := svc.GetMoneyEntryReceipt(inc.ID)
	if err != nil || got.FileName != "receipt.pdf" || got.Base64 != payload {
		t.Fatalf("receipt read failed: %+v (%v)", got, err)
	}
	if _, err := svc.SetMoneyEntryReceipt(inc.ID, "note.txt", "text/plain", base64.StdEncoding.EncodeToString([]byte("hello text"))); err == nil {
		t.Fatal("expected non-image/PDF receipt to fail")
	}

	ov, err := svc.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if ov.Currency != "USD" || ov.Revenue != 3000 || ov.Expenses != 450.25 || ov.Profit != 2549.75 {
		t.Fatalf("unexpected overview money: %+v", ov)
	}
	if len(ov.Monthly) != 6 || ov.Monthly[5].Month != month || ov.Monthly[5].Income != 3000 {
		t.Fatalf("unexpected monthly series: %+v", ov.Monthly)
	}
	if len(ov.TopClients) != 1 || ov.TopClients[0].Name != "Acme" || ov.TopClients[0].Income != 3000 {
		t.Fatalf("unexpected top clients: %+v", ov.TopClients)
	}
	if ov.ClientCount != 1 || len(ov.RecentActivity) == 0 {
		t.Fatalf("unexpected overview counts: %+v", ov)
	}
	if err := svc.DeleteMoneyEntry(inc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetMoneyEntryReceipt(inc.ID); err == nil {
		t.Fatal("expected receipt gone with the entry")
	}
	if err := svc.DeleteMoneyCategory(cat.ID); err != nil {
		t.Fatal(err)
	}
}

type queryingDirectory struct {
	svc      *Service
	projects map[int64]string
	tasks    map[int64]string
}

func (d queryingDirectory) ProjectName(id int64) (string, bool) {
	// Hit the store so the single-connection SQLite pool is exercised, just
	// like the real app directory does.
	var one int
	_ = d.svc.db.DB().QueryRow(`SELECT 1`).Scan(&one)
	name, ok := d.projects[id]
	return name, ok
}

func (d queryingDirectory) TaskTitle(id int64) (string, bool) {
	var one int
	_ = d.svc.db.DB().QueryRow(`SELECT 1`).Scan(&one)
	title, ok := d.tasks[id]
	return title, ok
}

func TestDirectoryLookupsDoNotDeadlockListScans(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetDirectory(queryingDirectory{
		svc:      svc,
		projects: map[int64]string{7: "Website Redesign"},
		tasks:    map[int64]string{9: "Build login"},
	})
	client, err := svc.CreateClient(ClientInput{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	month := time.Now().Format("2006-01")
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{
		Date: month + "-05", Kind: "income", Amount: 500, ClientID: client.ID, ProjectID: 7,
	}); err != nil {
		t.Fatal(err)
	}
	entries, err := svc.ListMoneyEntries(MoneyFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ProjectName != "Website Redesign" {
		t.Fatalf("money labels missing: %+v", entries)
	}
	if _, err := svc.CreateTimeEntry(TimeEntryInput{
		ProjectID: 7, TaskID: 9, Description: "Design", Date: month + "-05",
		StartTime: "09:00", DurationMinutes: 60, Billable: true, HourlyRate: 80,
	}); err != nil {
		t.Fatal(err)
	}
	timeEntries, err := svc.ListTimeEntries(TimeEntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(timeEntries) != 1 || timeEntries[0].ProjectName != "Website Redesign" || timeEntries[0].TaskTitle != "Build login" {
		t.Fatalf("time labels missing: %+v", timeEntries)
	}
	if _, err := svc.Overview(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartTimer(TimerStartInput{ProjectID: 7, Description: "Running"}); err != nil {
		t.Fatal(err)
	}
	timer, err := svc.RunningTimer()
	if err != nil || timer == nil || timer.ProjectName != "Website Redesign" {
		t.Fatalf("running timer labels missing: %+v (%v)", timer, err)
	}
}

func TestTimeTracking(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetDirectory(stubDirectory{
		projects: map[int64]string{3: "App Build"},
		tasks:    map[int64]string{9: "Build login"},
	})
	client, _ := svc.CreateClient(ClientInput{Name: "Acme"})
	if _, err := svc.CreateTimeEntry(TimeEntryInput{Date: "2026-01-10", StartTime: "09:00", DurationMinutes: 0}); err == nil {
		t.Fatal("expected zero duration to fail")
	}
	e, err := svc.CreateTimeEntry(TimeEntryInput{
		ProjectID: 3, TaskID: 9, ClientID: client.ID, Description: "Design work",
		Date: "2026-01-10", StartTime: "09:30", DurationMinutes: 90, Billable: true, HourlyRate: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.Date != "2026-01-10" || e.StartTime != "09:30" || e.DurationMinutes != 90 || e.Running {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if e.Amount != 120 || e.ProjectName != "App Build" || e.TaskTitle != "Build login" || e.ClientName != "Acme" {
		t.Fatalf("entry labels/amount wrong: %+v", e)
	}
	marked, err := svc.SetTimeEntryInvoiced(e.ID, true)
	if err != nil || !marked.Invoiced {
		t.Fatalf("invoiced flag failed: %+v (%v)", marked, err)
	}
	upd, err := svc.UpdateTimeEntry(TimeEntryInput{ID: e.ID, ProjectID: 3, Description: "Updated work", Date: "2026-01-11", StartTime: "10:00", DurationMinutes: 60, Billable: true, HourlyRate: 100})
	if err != nil {
		t.Fatal(err)
	}
	if upd.DurationMinutes != 60 || upd.Date != "2026-01-11" || upd.StartTime != "10:00" || upd.Amount != 100 {
		t.Fatalf("update failed: %+v", upd)
	}

	timer, err := svc.StartTimer(TimerStartInput{ProjectID: 3, Description: "Timed work", Billable: true, HourlyRate: 60})
	if err != nil {
		t.Fatal(err)
	}
	if !timer.Running || timer.EndAt != "" {
		t.Fatalf("expected running timer: %+v", timer)
	}
	if _, err := svc.StartTimer(TimerStartInput{Description: "Second"}); err == nil {
		t.Fatal("expected second running timer to fail")
	}
	if _, err := svc.SetTimeEntryInvoiced(timer.ID, true); err == nil {
		t.Fatal("expected running timer to refuse invoiced flag")
	}
	running, err := svc.RunningTimer()
	if err != nil || running == nil || running.ID != timer.ID {
		t.Fatalf("expected running timer lookup, got %+v (%v)", running, err)
	}
	stopped, err := svc.StopTimer(timer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Running || stopped.DurationMinutes < 1 || stopped.EndAt == "" {
		t.Fatalf("timer did not stop: %+v", stopped)
	}
	if _, err := svc.StopTimer(timer.ID); err == nil {
		t.Fatal("expected stopping a stopped timer to fail")
	}
	if err := svc.DeleteTimeEntry(e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetTimeEntry(e.ID); err == nil {
		t.Fatal("expected deleted entry to be missing")
	}
}

func TestMoneyReceiptLazyFetchHook(t *testing.T) {
	svc, dir := newTestService(t)
	entry, err := svc.CreateMoneyEntry(MoneyEntryInput{Kind: "expense", Amount: 12.5})
	if err != nil {
		t.Fatal(err)
	}
	payloadRaw := []byte("%PDF-1.4 synced receipt")
	payload := base64.StdEncoding.EncodeToString(payloadRaw)
	withReceipt, err := svc.SetMoneyEntryReceipt(entry.ID, "receipt.pdf", "application/pdf", payload)
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join(dir, "attachments", "business"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one stored receipt, got %d (%v)", len(files), err)
	}
	storedPath := filepath.Join(dir, "attachments", "business", files[0].Name())
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	pending, err := svc.GetMoneyEntry(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !pending.ReceiptPending {
		t.Fatalf("expected receipt placeholder to be pending: %+v", pending)
	}
	var fetched int64
	svc.SetAttachmentFetcher(func(id int64) error {
		fetched = id
		return os.WriteFile(storedPath, payloadRaw, 0o600)
	})
	got, err := svc.GetMoneyEntryReceipt(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetched != withReceipt.ReceiptID || got.Base64 != payload {
		t.Fatalf("unexpected fetch result: id=%d got=%+v", fetched, got)
	}
	loaded, err := svc.GetMoneyEntry(entry.ID)
	if err != nil || loaded.ReceiptPending {
		t.Fatalf("expected receipt loaded, got %+v (%v)", loaded, err)
	}
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	svc.SetAttachmentFetcher(func(id int64) error { return os.ErrNotExist })
	if _, err := svc.GetMoneyEntryReceipt(entry.ID); err == nil {
		t.Fatal("expected fetch error to propagate")
	}
}
