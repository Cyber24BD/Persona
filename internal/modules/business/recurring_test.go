package business

import "testing"

func TestRecurringInvoiceGeneration(t *testing.T) {
	svc, _ := newTestService(t)
	client, err := svc.CreateClient(ClientInput{Name: "Retainer Client", Kind: "company", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := svc.CreateInvoice(InvoiceInput{
		ClientID: client.ID, IssueDate: "2026-12-01", DueDate: "2026-12-15", Status: "sent",
		NotesMD: "Monthly retainer", TaxPct: 10,
		Items: []InvoiceItemInput{{Description: "Retainer", Quantity: 1, UnitPrice: 500}},
		Recurrence: "monthly", RecurrenceNext: "2026-12-20", RecurrenceEnd: "2027-03-31",
	})
	if err != nil {
		t.Fatal(err)
	}
	if root.Recurrence != "monthly" || root.RecurrenceNext != "2026-12-20" || root.RecurrenceEnd != "2027-03-31" {
		t.Fatalf("root recurrence = %+v", root)
	}
	// Generate two periods up to Jan 20.
	gen, err := svc.GenerateRecurringInvoices("2027-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(gen) != 2 {
		t.Fatalf("generated %d invoices, want 2", len(gen))
	}
	if gen[0].IssueDate != "2026-12-20" || gen[0].DueDate != "2027-01-03" || gen[0].Status != "draft" {
		t.Fatalf("first child = %+v", gen[0])
	}
	if gen[1].IssueDate != "2027-01-20" || gen[1].RecurrenceParentID != root.ID {
		t.Fatalf("second child = %+v", gen[1])
	}
	if len(gen[0].Items) != 1 || gen[0].Items[0].Description != "Retainer" || gen[0].TaxPct != 10 {
		t.Fatalf("child copied fields wrongly: %+v", gen[0])
	}
	rootAfter, _ := svc.GetInvoice(root.ID)
	if rootAfter.RecurrenceNext != "2027-02-20" {
		t.Fatalf("root next = %q", rootAfter.RecurrenceNext)
	}
	// No new invoices when nothing is due.
	again, err := svc.GenerateRecurringInvoices("2027-01-20")
	if err != nil || len(again) != 0 {
		t.Fatalf("second run = %d, err=%v", len(again), err)
	}
	// Advance past the end date: two more invoices and the root stops.
	gen2, err := svc.GenerateRecurringInvoices("2027-04-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(gen2) != 2 || gen2[0].IssueDate != "2027-02-20" || gen2[1].IssueDate != "2027-03-20" {
		t.Fatalf("ended series generation = %+v", gen2)
	}
	rootEnd, _ := svc.GetInvoice(root.ID)
	if rootEnd.RecurrenceNext != "" {
		t.Fatalf("ended root next = %q, want empty", rootEnd.RecurrenceNext)
	}
	if more, err := svc.GenerateRecurringInvoices("2028-01-01"); err != nil || len(more) != 0 {
		t.Fatalf("after end more=%d err=%v", len(more), err)
	}
	// Children never generate their own series.
	for _, c := range gen2 {
		if c.RecurrenceParentID != root.ID {
			t.Fatalf("child parent = %d", c.RecurrenceParentID)
		}
	}
}

func TestRecurrenceValidationAndDefaultNext(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.CreateInvoice(InvoiceInput{IssueDate: "2026-12-01", Recurrence: "hourly"}); err == nil {
		t.Fatal("expected invalid recurrence error")
	}
	inv, err := svc.CreateInvoice(InvoiceInput{
		IssueDate: "2026-12-01", Status: "draft", Recurrence: "weekly",
		Items: []InvoiceItemInput{{Description: "Weekly", Quantity: 1, UnitPrice: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv.RecurrenceNext != "2026-12-08" {
		t.Fatalf("default next = %q", inv.RecurrenceNext)
	}
	if _, err := svc.CreateInvoice(InvoiceInput{
		IssueDate: "2026-12-01", Recurrence: "monthly", RecurrenceNext: "2026-12-20", RecurrenceEnd: "2026-12-10",
	}); err == nil {
		t.Fatal("expected end-before-next error")
	}
}
