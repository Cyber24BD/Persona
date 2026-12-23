package business

import (
	"strings"
	"testing"
)

func TestExportInvoiceHTMLIsSafeAndComplete(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.db.SetSetting("currency", "EUR"); err != nil {
		t.Fatal(err)
	}
	if err := svc.db.SetSetting("profile_name", "Alex <Studio>"); err != nil {
		t.Fatal(err)
	}
	client, err := svc.CreateClient(ClientInput{
		Name: "Acme <script>alert(1)</script>", Company: "Acme & Co", Email: "billing@acme.test", Kind: "company", Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	inv, err := svc.CreateInvoice(InvoiceInput{
		ClientID:  client.ID,
		IssueDate: "2026-12-23",
		DueDate:   "2026-12-30",
		Status:    "sent",
		TaxPct:    10,
		Discount:  5,
		NotesMD:   "Pay by bank <b>transfer</b>",
		Items: []InvoiceItemInput{
			{Description: "Design <work>", Quantity: 2, UnitPrice: 100},
			{Description: "Consulting", Quantity: 1.5, UnitPrice: 50},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	content, fileName, err := svc.ExportInvoiceHTML(inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fileName, "invoice-") || !strings.HasSuffix(fileName, ".html") {
		t.Fatalf("fileName = %q", fileName)
	}
	for _, want := range []string{
		"<!doctype html>", "Content-Security-Policy", "default-src 'none'",
		"&lt;script&gt;alert(1)&lt;/script&gt;", "Alex &lt;Studio&gt;",
		"Invoice", inv.Number, "Acme &amp; Co", "billing@acme.test",
		"Design &lt;work&gt;", "Consulting", "EUR 200.00", "EUR 75.00",
		"Pay by bank &lt;b&gt;transfer&lt;/b&gt;", "Balance due",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("invoice HTML missing %q", want)
		}
	}
	if strings.Contains(content, "<script>alert") || strings.Contains(content, "<b>transfer</b>") {
		t.Fatal("unescaped user content leaked into invoice HTML")
	}
	if strings.Contains(content, "http://") || strings.Contains(content, "https://") {
		t.Fatal("invoice HTML must not load remote resources")
	}
	if _, _, err := svc.ExportInvoiceHTML(99999); err == nil {
		t.Fatal("expected an error for an unknown invoice")
	}
}

func TestExportCSVsEscapeFieldsAndRespectFilters(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.db.SetSetting("currency", "GBP"); err != nil {
		t.Fatal(err)
	}
	client, err := svc.CreateClient(ClientInput{Name: `Acme, "Ltd"`, Kind: "company", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateInvoice(InvoiceInput{
		ClientID: client.ID, IssueDate: "2026-12-23", DueDate: "2026-12-30", Status: "sent",
		NotesMD: "Line one\nLine two", Items: []InvoiceItemInput{{Description: "Work", Quantity: 1, UnitPrice: 50}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{
		Date: "2026-12-23", Kind: "expense", Amount: 12.5, AccountLabel: `Checking, "main"`, NotesMD: "coffee, team",
	}); err != nil {
		t.Fatal(err)
	}
	invCSV, invCount, err := svc.ExportInvoicesCSV(InvoiceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if invCount != 1 || !strings.HasPrefix(invCSV, "\ufeff") || !strings.Contains(invCSV, "Number,Client,Issue Date") {
		t.Fatalf("invoice csv = %q count=%d", invCSV, invCount)
	}
	for _, want := range []string{`"Acme, ""Ltd"""`, "GBP", `"Line one` + "\n" + `Line two"`, "50.00"} {
		if !strings.Contains(invCSV, want) {
			t.Errorf("invoice CSV missing %q\n%s", want, invCSV)
		}
	}
	if _, count, err := svc.ExportInvoicesCSV(InvoiceFilter{Status: "draft"}); err != nil || count != 0 {
		t.Fatalf("draft filter count=%d err=%v", count, err)
	}
	moneyCSV, moneyCount, err := svc.ExportMoneyCSV(MoneyFilter{Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	if moneyCount != 1 || !strings.Contains(moneyCSV, "Date,Kind,Amount,Currency") {
		t.Fatalf("money csv = %q count=%d", moneyCSV, moneyCount)
	}
	for _, want := range []string{`"Checking, ""main"""`, `"coffee, team"`, "12.50", "GBP"} {
		if !strings.Contains(moneyCSV, want) {
			t.Errorf("money CSV missing %q\n%s", want, moneyCSV)
		}
	}
	if _, count, err := svc.ExportMoneyCSV(MoneyFilter{Kind: "income"}); err != nil || count != 0 {
		t.Fatalf("income filter count=%d err=%v", count, err)
	}
}
