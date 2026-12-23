package business

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// UpcomingBill is one expanded occurrence of a recurring money rule.
type UpcomingBill struct {
	RuleID         int64   `json:"ruleId"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"` // income | expense
	Amount         float64 `json:"amount"`
	Frequency      string  `json:"frequency"`
	DueDate        string  `json:"dueDate"`
	DaysUntil      int     `json:"daysUntil"`
	CategoryID     int64   `json:"categoryId"`
	CategoryName   string  `json:"categoryName"`
	CategoryColor  string  `json:"categoryColor"`
	IsSubscription bool    `json:"isSubscription"`
	AutoPost       bool    `json:"autoPost"`
	ReminderDays   int     `json:"reminderDays"`
}

// SubscriptionItem is one active subscription normalized to monthly/yearly cost.
type SubscriptionItem struct {
	RuleID        int64   `json:"ruleId"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Amount        float64 `json:"amount"`
	Frequency     string  `json:"frequency"`
	MonthlyCost   float64 `json:"monthlyCost"`
	YearlyCost    float64 `json:"yearlyCost"`
	NextDate      string  `json:"nextDate"`
	CategoryName  string  `json:"categoryName"`
	CategoryColor string  `json:"categoryColor"`
}

// SubscriptionSummary aggregates active subscription rules.
type SubscriptionSummary struct {
	Currency          string             `json:"currency"`
	Count             int                `json:"count"`
	MonthlyTotal      float64            `json:"monthlyTotal"`
	YearlyTotal       float64            `json:"yearlyTotal"`
	Items             []SubscriptionItem `json:"items"`
	NextRenewal       string             `json:"nextRenewal"`
	NextRenewalName   string             `json:"nextRenewalName"`
	NextRenewalAmount float64            `json:"nextRenewalAmount"`
	NextRenewalDays   int                `json:"nextRenewalDays"`
}

// BillReminder is emitted once per upcoming occurrence when it enters a rule's
// reminder window.
type BillReminder struct {
	RuleID         int64   `json:"ruleId"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Amount         float64 `json:"amount"`
	DueDate        string  `json:"dueDate"`
	DaysUntil      int     `json:"daysUntil"`
	CategoryName   string  `json:"categoryName"`
	CategoryColor  string  `json:"categoryColor"`
	IsSubscription bool    `json:"isSubscription"`
	ReminderDays   int     `json:"reminderDays"`
	Message        string  `json:"message"`
}

const (
	upcomingMaxOccurrences = 24
	scannerFastForwardCap  = 5000
)

func daysUntilDate(today, due string) int {
	todayT, err1 := time.Parse(dateLayout, today)
	dueT, err2 := time.Parse(dateLayout, due)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(dueT.Sub(todayT).Hours() / 24)
}

// nextOccurrenceOnOrAfter advances a rule's next date until it is on or after
// today, respecting its end date. It returns "" when the series has ended.
func nextOccurrenceOnOrAfter(rule RecurringRule, today string) string {
	occ := strings.TrimSpace(rule.NextDate)
	if occ == "" {
		return ""
	}
	if _, err := time.Parse(dateLayout, occ); err != nil {
		return ""
	}
	if rule.EndDate != "" && occ > rule.EndDate {
		return ""
	}
	for i := 0; occ < today && i < scannerFastForwardCap; i++ {
		next, err := advanceRuleDate(occ, rule.Frequency)
		if err != nil {
			return ""
		}
		occ = next
		if rule.EndDate != "" && occ > rule.EndDate {
			return ""
		}
	}
	if occ < today {
		return ""
	}
	return occ
}

// UpcomingBills expands active recurring rules into occurrences between today
// and today+days (default 30, clamped 1..365). Each rule yields at most 24
// occurrences; results are sorted by due date then name.
func (s *Service) UpcomingBills(days int) ([]UpcomingBill, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	today := todayStr()
	todayT, err := time.Parse(dateLayout, today)
	if err != nil {
		return nil, err
	}
	windowEnd := todayT.AddDate(0, 0, days).Format(dateLayout)
	rules, err := s.ListRules(RecurringRuleFilter{Active: "active"})
	if err != nil {
		return nil, err
	}
	out := []UpcomingBill{}
	for _, rule := range rules {
		occ := nextOccurrenceOnOrAfter(rule, today)
		if occ == "" {
			continue
		}
		for count := 0; count < upcomingMaxOccurrences && occ <= windowEnd; count++ {
			if rule.EndDate != "" && occ > rule.EndDate {
				break
			}
			out = append(out, UpcomingBill{
				RuleID:         rule.ID,
				Name:           rule.Name,
				Kind:           rule.Kind,
				Amount:         rule.Amount,
				Frequency:      rule.Frequency,
				DueDate:        occ,
				DaysUntil:      daysUntilDate(today, occ),
				CategoryID:     rule.CategoryID,
				CategoryName:   rule.CategoryName,
				CategoryColor:  rule.CategoryColor,
				IsSubscription: rule.IsSubscription,
				AutoPost:       rule.AutoPost,
				ReminderDays:   rule.ReminderDays,
			})
			next, err := advanceRuleDate(occ, rule.Frequency)
			if err != nil {
				break
			}
			occ = next
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DueDate != out[j].DueDate {
			return out[i].DueDate < out[j].DueDate
		}
		ni, nj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].RuleID < out[j].RuleID
	})
	return out, nil
}

// normalizedSubscriptionCost converts a recurring amount to monthly and yearly
// equivalents: weekly * 52 / 12, monthly as-is, quarterly / 3, yearly / 12.
func normalizedSubscriptionCost(amount float64, frequency string) (monthly, yearly float64) {
	switch frequency {
	case "weekly":
		monthly = amount * 52 / 12
	case "quarterly":
		monthly = amount / 3
	case "yearly":
		monthly = amount / 12
	default:
		monthly = amount
	}
	yearly = monthly * 12
	return monthly, yearly
}

// SubscriptionSummary totals active subscription rules with normalized monthly
// and yearly costs, and reports the next renewal.
func (s *Service) SubscriptionSummary() (SubscriptionSummary, error) {
	today := todayStr()
	rules, err := s.ListRules(RecurringRuleFilter{Active: "active", SubscriptionOnly: true})
	if err != nil {
		return SubscriptionSummary{}, err
	}
	out := SubscriptionSummary{Currency: s.currencyCode(), Items: []SubscriptionItem{}}
	var monthlySum, yearlySum float64
	for _, rule := range rules {
		if rule.EndDate != "" && rule.EndDate < today {
			continue
		}
		monthly, yearly := normalizedSubscriptionCost(rule.Amount, rule.Frequency)
		monthlySum += monthly
		yearlySum += yearly
		out.Items = append(out.Items, SubscriptionItem{
			RuleID:        rule.ID,
			Name:          rule.Name,
			Kind:          rule.Kind,
			Amount:        rule.Amount,
			Frequency:     rule.Frequency,
			MonthlyCost:   round2(monthly),
			YearlyCost:    round2(yearly),
			NextDate:      rule.NextDate,
			CategoryName:  rule.CategoryName,
			CategoryColor: rule.CategoryColor,
		})
		nextOcc := nextOccurrenceOnOrAfter(rule, today)
		if nextOcc != "" {
			if out.NextRenewal == "" || nextOcc < out.NextRenewal ||
				(nextOcc == out.NextRenewal && strings.ToLower(rule.Name) < strings.ToLower(out.NextRenewalName)) {
				out.NextRenewal = nextOcc
				out.NextRenewalName = rule.Name
				out.NextRenewalAmount = rule.Amount
				out.NextRenewalDays = daysUntilDate(today, nextOcc)
			}
		}
	}
	out.Count = len(out.Items)
	out.MonthlyTotal = round2(monthlySum)
	out.YearlyTotal = round2(yearlySum)
	sort.SliceStable(out.Items, func(i, j int) bool {
		ni, nj := strings.ToLower(out.Items[i].Name), strings.ToLower(out.Items[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out.Items[i].RuleID < out.Items[j].RuleID
	})
	return out, nil
}

// SetBillReminderHook sets the callback invoked when a bill reminder fires.
func (s *Service) SetBillReminderHook(fn func(BillReminder)) {
	s.billReminderMu.Lock()
	s.billReminderHook = fn
	s.billReminderMu.Unlock()
}

// CheckBillRemindersAt fires a reminder once per upcoming occurrence: for each
// active rule whose next date is between today and reminder_days ahead and
// whose reminder_fired_for marker differs from next_date, it marks
// reminder_fired_for = next_date and returns the reminder. Deterministic for a
// given now; results sort by due date then name.
func (s *Service) CheckBillRemindersAt(now time.Time) ([]BillReminder, error) {
	today := now.Format(dateLayout)
	rules, err := s.ListRules(RecurringRuleFilter{Active: "active"})
	if err != nil {
		return nil, err
	}
	out := []BillReminder{}
	currency := s.currencyCode()
	for _, rule := range rules {
		if rule.NextDate == "" || rule.ReminderFiredFor == rule.NextDate {
			continue
		}
		if rule.EndDate != "" && rule.NextDate > rule.EndDate {
			continue
		}
		if _, err := time.Parse(dateLayout, rule.NextDate); err != nil {
			continue
		}
		daysUntil := daysUntilDate(today, rule.NextDate)
		if daysUntil < 0 || daysUntil > rule.ReminderDays {
			continue
		}
		// Claim the occurrence atomically without touching synced columns
		// (reminder_fired_for is device-local).
		res, err := s.db.DB().Exec(
			`UPDATE recurring_money_rules SET reminder_fired_for = ? WHERE id = ? AND active = 1 AND reminder_fired_for != ?`,
			rule.NextDate, rule.ID, rule.NextDate,
		)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		dueText := "due today"
		if daysUntil > 0 {
			dueText = fmt.Sprintf("due in %d day(s)", daysUntil)
		}
		out = append(out, BillReminder{
			RuleID:         rule.ID,
			Name:           rule.Name,
			Kind:           rule.Kind,
			Amount:         rule.Amount,
			DueDate:        rule.NextDate,
			DaysUntil:      daysUntil,
			CategoryName:   rule.CategoryName,
			CategoryColor:  rule.CategoryColor,
			IsSubscription: rule.IsSubscription,
			ReminderDays:   rule.ReminderDays,
			Message:        fmt.Sprintf("%s (%s %.2f) is %s.", rule.Name, currency, rule.Amount, dueText),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DueDate != out[j].DueDate {
			return out[i].DueDate < out[j].DueDate
		}
		ni, nj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].RuleID < out[j].RuleID
	})
	return out, nil
}
