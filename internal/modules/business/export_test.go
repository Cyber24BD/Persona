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
