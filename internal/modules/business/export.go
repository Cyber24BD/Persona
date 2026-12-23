package business

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
)

// ExportInvoiceHTML renders a print-ready, self-contained HTML invoice. All
// user-provided fields are escaped and the document has no scripts or remote
// resources, so it is safe to open in any browser and print to PDF.
func (s *Service) ExportInvoiceHTML(id int64) (string, string, error) {
	inv, err := s.GetInvoice(id)
	if err != nil {
		return "", "", err
	}
	currency := "USD"
	if cur, ok, _ := s.db.GetSetting("currency"); ok && strings.TrimSpace(cur) != "" {
		currency = strings.ToUpper(strings.TrimSpace(cur))
	}
	profile := ""
	if p, ok, _ := s.db.GetSetting("profile_name"); ok {
		profile = strings.TrimSpace(p)
	}
	var client Client
	if inv.ClientID > 0 {
		if c, err := s.GetClient(inv.ClientID); err == nil {
			client = c
		}
	}
	clientName := strings.TrimSpace(inv.ClientName)
	if clientName == "" {
		clientName = strings.TrimSpace(client.Name)
	}

	var b strings.Builder
	esc := html.EscapeString
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\">\n")
	b.WriteString("<title>Invoice " + esc(inv.Number) + "</title>\n")
	b.WriteString(`<style>
:root { color-scheme: light; }
* { box-sizing: border-box; }
@page { size: A4; margin: 16mm; }
body { margin: 0; background: #f2f1ed; color: #17181a; font-family: "Inter", "Segoe UI", system-ui, -apple-system, sans-serif; font-size: 13.5px; line-height: 1.5; -webkit-font-smoothing: antialiased; }
.invoice { max-width: 820px; margin: 24px auto; background: #fff; border: 1px solid #e3dfd6; border-radius: 12px; padding: 36px 40px; }
.top { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; border-bottom: 2px solid #17181a; padding-bottom: 20px; }
.brand { font-size: 12px; font-weight: 700; letter-spacing: .16em; text-transform: uppercase; color: #4f46e5; }
h1 { margin: 4px 0 2px; font-size: 30px; letter-spacing: -.02em; }
.num { font-family: "JetBrains Mono", ui-monospace, monospace; color: #3b3e44; }
.status { display: inline-block; border-radius: 999px; padding: 5px 12px; font-size: 11.5px; font-weight: 600; text-transform: uppercase; letter-spacing: .06em; background: #eceafb; color: #4f46e5; }
.status-paid { background: #e3f3ea; color: #157f52; }
.status-overdue { background: #fbe6e3; color: #b4291f; }
.status-void { background: #f1efe9; color: #777a80; }
.status-draft { background: #f1efe9; color: #3b3e44; }
.status-partially_paid { background: #fbf0dc; color: #a35f05; }
.status-sent { background: #e6ecfa; color: #2856b8; }
.parties { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; margin: 24px 0; }
.label { font-size: 10.5px; font-weight: 700; letter-spacing: .12em; text-transform: uppercase; color: #777a80; }
.name { font-size: 15px; font-weight: 600; margin-top: 4px; color: #17181a; }
.muted { color: #777a80; }
.meta { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 18px 0 22px; }
.meta div { border: 1px solid #e3dfd6; border-radius: 8px; padding: 10px 12px; }
.meta .value { margin-top: 3px; font-weight: 600; color: #17181a; }
table { width: 100%; border-collapse: collapse; }
th { text-align: left; font-size: 10.5px; font-weight: 700; letter-spacing: .1em; text-transform: uppercase; color: #777a80; padding: 8px 10px; border-bottom: 1px solid #cfc9bc; }
td { padding: 10px; border-bottom: 1px solid #e3dfd6; vertical-align: top; }
th.right, td.right { text-align: right; white-space: nowrap; }
.totals { display: flex; justify-content: flex-end; margin-top: 18px; }
.totals-box { width: 290px; max-width: 100%; }
.row { display: flex; justify-content: space-between; gap: 16px; padding: 5px 0; }
.row.muted { color: #777a80; }
.row.total { border-top: 2px solid #17181a; margin-top: 4px; padding-top: 8px; font-size: 15px; font-weight: 700; color: #17181a; }
.row.balance { border-top: 1px solid #e3dfd6; margin-top: 4px; padding-top: 7px; font-weight: 700; }
.notes { margin-top: 22px; border: 1px solid #e3dfd6; border-radius: 8px; background: #fbfaf7; padding: 12px 14px; white-space: pre-wrap; color: #3b3e44; }
.section { margin-top: 24px; }
footer { margin-top: 28px; border-top: 1px solid #e3dfd6; padding-top: 12px; font-size: 11px; color: #777a80; display: flex; justify-content: space-between; gap: 12px; }
@media (max-width: 640px) { .invoice { margin: 0; border: 0; border-radius: 0; padding: 22px 18px; } .parties, .meta { grid-template-columns: 1fr; } .top { flex-direction: column; } }
@media print { body { background: #fff; } .invoice { border: 0; border-radius: 0; margin: 0; max-width: none; padding: 0; } }
</style>
</head>
<body>
<main class="invoice">
`)
	b.WriteString("<header class=\"top\"><div>")
	if profile != "" {
		b.WriteString("<div class=\"brand\">" + esc(profile) + "</div>")
	} else {
		b.WriteString("<div class=\"brand\">Persona</div>")
	}
	b.WriteString("<h1>Invoice</h1><div class=\"num\">" + esc(inv.Number) + "</div></div>")
	b.WriteString("<span class=\"status status-" + statusSlug(inv.Status) + "\">" + esc(statusLabel(inv.Status)) + "</span></header>\n")

	b.WriteString("<section class=\"parties\">")
	b.WriteString("<div><div class=\"label\">Bill to</div>")
	if clientName == "" {
		b.WriteString("<div class=\"name muted\">No client</div>")
	} else {
		b.WriteString("<div class=\"name\">" + esc(clientName) + "</div>")
		if client.Company != "" && client.Company != clientName {
			b.WriteString("<div>" + esc(client.Company) + "</div>")
		}
		for _, line := range []string{client.Email, client.Phone, client.Address} {
			if strings.TrimSpace(line) != "" {
				b.WriteString("<div class=\"muted\">" + esc(line) + "</div>")
			}
		}
	}
	b.WriteString("</div>")
	b.WriteString("<div><div class=\"label\">Currency</div><div class=\"name\">" + esc(currency) + "</div><div class=\"muted\">All amounts in " + esc(currency) + "</div></div>")
	b.WriteString("</section>\n")

	b.WriteString("<section class=\"meta\">")
	b.WriteString("<div><div class=\"label\">Issued</div><div class=\"value\">" + esc(inv.IssueDate) + "</div></div>")
	b.WriteString("<div><div class=\"label\">Due</div><div class=\"value\">" + esc(inv.DueDate) + "</div></div>")
	b.WriteString("<div><div class=\"label\">Status</div><div class=\"value\">" + esc(statusLabel(inv.Status)) + "</div></div>")
	b.WriteString("</section>\n")

	b.WriteString("<table><thead><tr><th>Description</th><th class=\"right\">Qty</th><th class=\"right\">Unit price</th><th class=\"right\">Amount</th></tr></thead><tbody>")
	if len(inv.Items) == 0 {
		b.WriteString("<tr><td colspan=\"4\" class=\"muted\">No line items.</td></tr>")
	}
	for _, it := range inv.Items {
		b.WriteString("<tr><td>" + esc(it.Description) + "</td>")
		b.WriteString("<td class=\"right\">" + esc(formatQty(it.Quantity)) + "</td>")
		b.WriteString("<td class=\"right\">" + esc(formatMoney(it.UnitPrice, currency)) + "</td>")
		b.WriteString("<td class=\"right\">" + esc(formatMoney(it.Amount, currency)) + "</td></tr>")
	}
	b.WriteString("</tbody></table>\n")

	b.WriteString("<div class=\"totals\"><div class=\"totals-box\">")
	b.WriteString("<div class=\"row muted\"><span>Subtotal</span><span>" + esc(formatMoney(inv.Subtotal, currency)) + "</span></div>")
	if inv.Discount > 0 {
		b.WriteString("<div class=\"row muted\"><span>Discount</span><span>−" + esc(formatMoney(inv.Discount, currency)) + "</span></div>")
	}
	if inv.TaxPct > 0 {
		tax := math.Round((inv.Total-inv.Subtotal+inv.Discount)*100) / 100
		b.WriteString("<div class=\"row muted\"><span>Tax (" + esc(strconv.FormatFloat(inv.TaxPct, 'f', -1, 64)) + "%)</span><span>" + esc(formatMoney(tax, currency)) + "</span></div>")
	}
	b.WriteString("<div class=\"row total\"><span>Total</span><span>" + esc(formatMoney(inv.Total, currency)) + "</span></div>")
	b.WriteString("<div class=\"row muted\"><span>Paid</span><span>" + esc(formatMoney(inv.Paid, currency)) + "</span></div>")
	b.WriteString("<div class=\"row balance\"><span>Balance due</span><span>" + esc(formatMoney(inv.Balance, currency)) + "</span></div>")
	b.WriteString("</div></div>\n")

	if strings.TrimSpace(inv.NotesMD) != "" {
		b.WriteString("<div class=\"notes\">" + esc(inv.NotesMD) + "</div>\n")
	}
	if len(inv.Payments) > 0 {
		b.WriteString("<section class=\"section\"><div class=\"label\">Payments</div><table><thead><tr><th>Date</th><th class=\"right\">Amount</th><th>Method</th><th>Note</th></tr></thead><tbody>")
		for _, p := range inv.Payments {
			b.WriteString("<tr><td>" + esc(p.Date) + "</td><td class=\"right\">" + esc(formatMoney(p.Amount, currency)) + "</td><td>" + esc(p.Method) + "</td><td>" + esc(p.Note) + "</td></tr>")
		}
		b.WriteString("</tbody></table></section>\n")
	}
	b.WriteString("<footer><span>Generated by Persona · local-first personal manager</span><span>" + esc(inv.Number) + "</span></footer>\n")
	b.WriteString("</main>\n</body>\n</html>\n")

	fileName := "invoice-" + slugInvoiceNumber(inv.Number) + ".html"
	return b.String(), fileName, nil
}

func statusSlug(status string) string {
	switch status {
	case "paid", "partially_paid", "overdue", "draft", "sent", "void":
		return status
	default:
		return "draft"
	}
}

func statusLabel(status string) string {
	switch status {
	case "paid":
		return "Paid"
	case "partially_paid":
		return "Partially paid"
	case "overdue":
		return "Overdue"
	case "draft":
		return "Draft"
	case "sent":
		return "Sent"
	case "void":
		return "Void"
	default:
		return status
	}
}

func slugInvoiceNumber(number string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(number)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 60 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "invoice"
	}
	return out
}

func formatQty(q float64) string {
	if math.Abs(q-math.Round(q)) < 0.0000001 {
		return strconv.FormatInt(int64(math.Round(q)), 10)
	}
	return strconv.FormatFloat(q, 'f', 2, 64)
}

// ExportInvoicesCSV builds an RFC 4180 CSV of invoices matching the filter.
func (s *Service) ExportInvoicesCSV(filter InvoiceFilter) (string, int, error) {
	list, err := s.ListInvoices(filter)
	if err != nil {
		return "", 0, err
	}
	currency := "USD"
	if cur, ok, _ := s.db.GetSetting("currency"); ok && strings.TrimSpace(cur) != "" {
		currency = strings.ToUpper(strings.TrimSpace(cur))
	}
	var b strings.Builder
	b.WriteString("\ufeff")
	writeCSVRow(&b, "Number", "Client", "Issue Date", "Due Date", "Status", "Currency", "Subtotal", "Discount", "Tax %", "Total", "Paid", "Balance", "Recurrence", "Next Issue", "Recurrence End", "Notes")
	for _, inv := range list {
		writeCSVRow(&b,
			inv.Number, inv.ClientName, inv.IssueDate, inv.DueDate, inv.Status, currency,
			fmt.Sprintf("%.2f", inv.Subtotal), fmt.Sprintf("%.2f", inv.Discount),
			strconv.FormatFloat(inv.TaxPct, 'f', -1, 64),
			fmt.Sprintf("%.2f", inv.Total), fmt.Sprintf("%.2f", inv.Paid), fmt.Sprintf("%.2f", inv.Balance),
			inv.Recurrence, inv.RecurrenceNext, inv.RecurrenceEnd, inv.NotesMD,
		)
	}
	return b.String(), len(list), nil
}

// ExportMoneyCSV builds an RFC 4180 CSV of money entries matching the filter.
func (s *Service) ExportMoneyCSV(filter MoneyFilter) (string, int, error) {
	list, err := s.ListMoneyEntries(filter)
	if err != nil {
		return "", 0, err
	}
	currency := "USD"
	if cur, ok, _ := s.db.GetSetting("currency"); ok && strings.TrimSpace(cur) != "" {
		currency = strings.ToUpper(strings.TrimSpace(cur))
	}
	var b strings.Builder
	b.WriteString("\ufeff")
	writeCSVRow(&b, "Date", "Kind", "Amount", "Currency", "Category", "Client", "Project", "Account", "Notes")
	for _, m := range list {
		writeCSVRow(&b,
			m.Date, m.Kind, fmt.Sprintf("%.2f", m.Amount), currency,
			m.CategoryName, m.ClientName, m.ProjectName, m.AccountLabel, m.NotesMD,
		)
	}
	return b.String(), len(list), nil
}

func writeCSVRow(b *strings.Builder, fields ...string) {
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(csvField(f))
	}
	b.WriteString("\r\n")
}

func csvField(s string) string {
	if !strings.ContainsAny(s, ",\"\r\n") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func formatMoney(amount float64, currency string) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	amount = math.Round(amount*100) / 100
	raw := strconv.FormatFloat(amount, 'f', 2, 64)
	parts := strings.SplitN(raw, ".", 2)
	intPart := parts[0]
	decPart := ""
	if len(parts) > 1 {
		decPart = parts[1]
	}
	var grouped strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(r)
	}
	prefix := currency
	if strings.TrimSpace(prefix) == "" {
		prefix = "USD"
	}
	sign := ""
	if neg {
		sign = "-"
	}
	if decPart == "" {
		return fmt.Sprintf("%s%s %s", sign, prefix, grouped.String())
	}
	return fmt.Sprintf("%s%s %s.%s", sign, prefix, grouped.String(), decPart)
}
