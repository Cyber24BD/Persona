package business

import (
	"sort"
	"strings"
	"time"
)

// Overview returns the Business dashboard numbers for the current month.
func (s *Service) Overview() (Overview, error) {
	now := time.Now()
	month := now.Format("2006-01")
	out := Overview{
		Currency:            "USD",
		Month:               month,
		OutstandingInvoices: []Invoice{},
		TopClients:          []TopClient{},
		Monthly:             []MonthTotals{},
		RecentActivity:      []ActivityItem{},
	}
	if cur, ok, err := s.db.GetSetting("currency"); err == nil && ok && strings.TrimSpace(cur) != "" {
		out.Currency = strings.ToUpper(strings.TrimSpace(cur))
	}

	// Money entries: this month totals plus the last six months series.
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	fromMonth := monthStart.AddDate(0, -5, 0).Format("2006-01")
	rows, err := s.db.DB().Query(
		`SELECT substr(date, 1, 7), kind, COALESCE(SUM(amount), 0) FROM money_entries WHERE date >= ? GROUP BY substr(date, 1, 7), kind`,
		fromMonth+"-01",
	)
	if err != nil {
		return Overview{}, err
	}
	incomeByMonth := map[string]float64{}
	expenseByMonth := map[string]float64{}
	for rows.Next() {
		var m, kind string
		var total float64
		if err := rows.Scan(&m, &kind, &total); err != nil {
			_ = rows.Close()
			return Overview{}, err
		}
		if kind == "income" {
			incomeByMonth[m] = round2(total)
		} else {
			expenseByMonth[m] = round2(total)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Overview{}, err
	}
	_ = rows.Close()
	out.Revenue = incomeByMonth[month]
	out.Expenses = expenseByMonth[month]
	out.Profit = round2(out.Revenue - out.Expenses)
	for i := 5; i >= 0; i-- {
		m := now.AddDate(0, -i, 0).Format("2006-01")
		out.Monthly = append(out.Monthly, MonthTotals{
			Month:   m,
			Income:  incomeByMonth[m],
			Expense: expenseByMonth[m],
		})
	}

	// Invoices: unpaid balance and the list of outstanding invoices.
	invoices, err := s.ListInvoices(InvoiceFilter{})
	if err != nil {
		return Overview{}, err
	}
	for _, inv := range invoices {
		if inv.Status == "draft" || inv.Status == "void" || inv.Balance <= 0.005 {
			continue
		}
		out.OutstandingInvoices = append(out.OutstandingInvoices, inv)
		out.OutstandingTotal = round2(out.OutstandingTotal + inv.Balance)
	}
	// Show the oldest due dates first, up to 10 rows on the dashboard.
	sort.SliceStable(out.OutstandingInvoices, func(i, j int) bool {
		if out.OutstandingInvoices[i].DueDate != out.OutstandingInvoices[j].DueDate {
			return out.OutstandingInvoices[i].DueDate < out.OutstandingInvoices[j].DueDate
		}
		return out.OutstandingInvoices[i].ID < out.OutstandingInvoices[j].ID
	})
	if len(out.OutstandingInvoices) > 10 {
		out.OutstandingInvoices = out.OutstandingInvoices[:10]
	}

	// Deals: weighted pipeline value for open deals.
	deals, err := s.ListDeals(DealFilter{Status: "open"})
	if err != nil {
		return Overview{}, err
	}
	for _, d := range deals {
		out.OpenDealCount++
		out.PipelineValue = round2(out.PipelineValue + d.Value*float64(d.Probability)/100)
	}

	// Clients, products and top clients by income.
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM clients`).Scan(&out.ClientCount); err != nil {
		return Overview{}, err
	}
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM products WHERE active = 1`).Scan(&out.ActiveProductCount); err != nil {
		return Overview{}, err
	}
	topRows, err := s.db.DB().Query(
		`SELECT COALESCE(m.client_id, 0), COALESCE(c.name, ''), COALESCE(SUM(m.amount), 0)
		 FROM money_entries m LEFT JOIN clients c ON c.id = m.client_id
		 WHERE m.kind = 'income' AND m.client_id IS NOT NULL
		 GROUP BY m.client_id ORDER BY SUM(m.amount) DESC LIMIT 5`,
	)
	if err != nil {
		return Overview{}, err
	}
	for topRows.Next() {
		var tc TopClient
		if err := topRows.Scan(&tc.ClientID, &tc.Name, &tc.Income); err != nil {
			_ = topRows.Close()
			return Overview{}, err
		}
		tc.Income = round2(tc.Income)
		out.TopClients = append(out.TopClients, tc)
	}
	if err := topRows.Err(); err != nil {
		_ = topRows.Close()
		return Overview{}, err
	}
	_ = topRows.Close()

	// Time tracking totals for the current month.
	entries, err := s.ListTimeEntries(TimeEntryFilter{})
	if err != nil {
		return Overview{}, err
	}
	for _, e := range entries {
		if !e.Running && strings.HasPrefix(e.Date, month) {
			out.TimeMinutesThisMonth += e.DurationMinutes
			if e.Billable {
				out.BillableMinutesMonth += e.DurationMinutes
			}
		}
		if e.Billable && !e.Invoiced && !e.Running {
			out.UninvoicedMinutes += e.DurationMinutes
		}
	}

	// Recent business activity across all business entity types.
	actRows, err := s.db.DB().Query(
		`SELECT id, entity_module, entity_id, kind, message, created_at FROM activity_log
		 WHERE entity_module LIKE 'business\_%' ESCAPE '\' ORDER BY id DESC LIMIT 10`,
	)
	if err != nil {
		return Overview{}, err
	}
	for actRows.Next() {
		var a ActivityItem
		if err := actRows.Scan(&a.ID, &a.Module, &a.EntityID, &a.Kind, &a.Message, &a.CreatedAt); err != nil {
			_ = actRows.Close()
			return Overview{}, err
		}
		out.RecentActivity = append(out.RecentActivity, a)
	}
	if err := actRows.Err(); err != nil {
		_ = actRows.Close()
		return Overview{}, err
	}
	_ = actRows.Close()
	return out, nil
}
