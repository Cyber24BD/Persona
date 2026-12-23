package business

import (
	"errors"
	"strings"
	"time"
)

func validRecurrence(rec string) bool {
	switch rec {
	case "weekly", "monthly", "quarterly", "yearly":
		return true
	}
	return false
}

func advanceRecurrenceDate(date, rec string) (string, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	switch rec {
	case "weekly":
		t = t.AddDate(0, 0, 7)
	case "monthly":
		t = t.AddDate(0, 1, 0)
	case "quarterly":
		t = t.AddDate(0, 3, 0)
	case "yearly":
		t = t.AddDate(1, 0, 0)
	default:
		return "", errors.New("recurrence must be weekly, monthly, quarterly or yearly")
	}
	return t.Format(dateLayout), nil
}

// GenerateRecurringInvoices creates draft invoices for every active recurring
// root whose next issue date is on or before today, advancing the root's next
// issue date each time. Returning children keep the recurrence label for
// context but never generate on their own.
func (s *Service) GenerateRecurringInvoices(today string) ([]Invoice, error) {
	today = strings.TrimSpace(today)
	if today == "" {
		today = todayStr()
	}
	if _, err := normOptionalDate(today, "today"); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(
		`SELECT id FROM invoices
		 WHERE recurrence != '' AND recurrence_next != '' AND COALESCE(recurrence_parent_id, 0) = 0
		   AND status != 'void' AND recurrence_next <= ?
		 ORDER BY recurrence_next, id`,
		today,
	)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	generated := []Invoice{}
	const maxPerRoot = 60
	const maxTotal = 200
	for _, id := range ids {
		if len(generated) >= maxTotal {
			break
		}
		root, err := s.GetInvoice(id)
		if err != nil {
			continue
		}
		for guard := 0; guard < maxPerRoot && len(generated) < maxTotal; guard++ {
			next := strings.TrimSpace(root.RecurrenceNext)
			if next == "" || next > today {
				break
			}
			if root.RecurrenceEnd != "" && next > root.RecurrenceEnd {
				_, _ = s.db.DB().Exec(`UPDATE invoices SET recurrence_next = '', updated_at = ? WHERE id = ?`, nowRFC(), root.ID)
				break
			}
			dueOffset := 14
			if root.IssueDate != "" && root.DueDate != "" {
				if a, errA := time.Parse(dateLayout, root.IssueDate); errA == nil {
					if b, errB := time.Parse(dateLayout, root.DueDate); errB == nil {
						dueOffset = int(b.Sub(a).Hours() / 24)
						if dueOffset < 0 {
							dueOffset = 0
						}
					}
				}
			}
			nextDate, err := time.Parse(dateLayout, next)
			if err != nil {
				break
			}
			items := make([]InvoiceItemInput, 0, len(root.Items))
			for _, it := range root.Items {
				items = append(items, InvoiceItemInput{
					Description: it.Description,
					Quantity:    it.Quantity,
					UnitPrice:   it.UnitPrice,
					ProductID:   it.ProductID,
				})
			}
			following, err := advanceRecurrenceDate(next, root.Recurrence)
			if err != nil {
				break
			}
			childNext := following
			if root.RecurrenceEnd != "" && following > root.RecurrenceEnd {
				childNext = ""
			}
			parentID := root.ID
			child, err := s.CreateInvoice(InvoiceInput{
				ClientID:           root.ClientID,
				IssueDate:          next,
				DueDate:            nextDate.AddDate(0, 0, dueOffset).Format(dateLayout),
				Status:             "draft",
				TaxPct:             root.TaxPct,
				Discount:           root.Discount,
				NotesMD:            root.NotesMD,
				Items:              items,
				Recurrence:         root.Recurrence,
				RecurrenceNext:     childNext,
				RecurrenceEnd:      root.RecurrenceEnd,
				RecurrenceParentID: parentID,
			})
			if err != nil {
				break
			}
			_, _ = s.db.DB().Exec(`UPDATE invoices SET recurrence_next = ?, updated_at = ? WHERE id = ?`, childNext, nowRFC(), root.ID)
			root.RecurrenceNext = childNext
			generated = append(generated, child)
			if childNext == "" {
				break
			}
		}
	}
	return generated, nil
}
