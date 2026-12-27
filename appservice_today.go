package main

import (
	"time"

	"persona/internal/app"
	"persona/internal/modules/focus"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/money"
	"persona/internal/modules/planner"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/todos"
)

// TodayService builds the Today dashboard payload.
type TodayService struct {
	rt *app.Runtime
}

func NewTodayService(rt *app.Runtime) *TodayService {
	return &TodayService{rt: rt}
}

// TodayFocus is the compact focus/Pomodoro summary on Today.
type TodayFocus struct {
	Date               string `json:"date"`
	Minutes            int    `json:"minutes"`
	Sessions           int    `json:"sessions"`
	Completed          int    `json:"completed"`
	Cancelled          int    `json:"cancelled"`
	BestSessionMinutes int    `json:"bestSessionMinutes"`
	CurrentStreakDays  int    `json:"currentStreakDays"`
}

// TodayView is the Today screen data.
type TodayView struct {
	Today             string                     `json:"today"`
	FocusActive       *focus.FocusSession        `json:"focusActive"`
	FocusToday        TodayFocus                 `json:"focusToday"`
	ActiveProjects    int                        `json:"activeProjects"`
	PausedProjects    int                        `json:"pausedProjects"`
	DueToday          int                        `json:"dueToday"`
	Overdue           int                        `json:"overdue"`
	OpenTodos         int                        `json:"openTodos"`
	CompletedToday    int                        `json:"completedToday"`
	Focus             []todos.Task               `json:"focus"`
	Projects          []projects.Project         `json:"projects"`
	BestStreak        int                        `json:"bestStreak"`
	Habits            []habits.TodayEntry        `json:"habits"`
	HabitsDone        int                        `json:"habitsDone"`
	HabitsTotal       int                        `json:"habitsTotal"`
	Events            []schedule.EventOccurrence `json:"events"`
	PlannerDay        planner.DayPlan            `json:"plannerDay"`
	Journal           *journal.Entry             `json:"journal"`
	GoalsActive       int                        `json:"goalsActive"`
	GoalsDueSoon      int                        `json:"goalsDueSoon"`
	Goals             []goals.Goal               `json:"goals"`
	IncomeThisMonth   float64                    `json:"incomeThisMonth"`
	ExpensesThisMonth float64                    `json:"expensesThisMonth"`
	ProfitThisMonth   float64                    `json:"profitThisMonth"`
	Currency          string                     `json:"currency"`
	Money             MoneyToday                 `json:"money"`
}

// MoneyToday is the personal money summary on the Today dashboard.
type MoneyToday struct {
	BaseCurrency          string               `json:"baseCurrency"`
	NetWorth              float64              `json:"netWorth"`
	MonthIncome           float64              `json:"monthIncome"`
	MonthExpense          float64              `json:"monthExpense"`
	MonthNet              float64              `json:"monthNet"`
	ActiveBudgets         []money.BudgetStatus `json:"activeBudgets"`
	BudgetAlertCount      int                  `json:"budgetAlertCount"`
	UpcomingSubscriptions []money.Subscription `json:"upcomingSubscriptions"`
	SubscriptionMonthly   float64              `json:"subscriptionMonthly"`
	PlanNext7Expense      float64              `json:"planNext7Expense"`
}

// GetToday returns the KPI numbers, today's focus tasks and active projects.
// today is the local date of the UI as YYYY-MM-DD; empty means the local date
// of the backend.
func (s *TodayService) GetToday(today string) (TodayView, error) {
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	counts, err := s.rt.Todos.TodayCounts(today)
	if err != nil {
		return TodayView{}, err
	}
	focusTasks, err := s.rt.Todos.ListTasks(todos.TaskFilter{View: "today", Today: today})
	if err != nil {
		return TodayView{}, err
	}
	if focusTasks == nil {
		focusTasks = []todos.Task{}
	}
	active, err := s.rt.Projects.ListProjects(projects.ProjectFilter{Status: "active"})
	if err != nil {
		return TodayView{}, err
	}
	stats, err := s.rt.Todos.ProjectStats()
	if err != nil {
		return TodayView{}, err
	}
	active = applyProjectStats(stats, active)
	if len(active) > 4 {
		active = active[:4]
	}
	if active == nil {
		active = []projects.Project{}
	}
	byStatus, err := s.rt.Projects.CountByStatus()
	if err != nil {
		return TodayView{}, err
	}
	habitBoard, err := s.rt.Habits.TodayBoard(today)
	if err != nil {
		return TodayView{}, err
	}
	if habitBoard.Entries == nil {
		habitBoard.Entries = []habits.TodayEntry{}
	}
	dayStart, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		return TodayView{}, err
	}
	events, err := s.rt.Schedule.ListEvents(schedule.EventFilter{
		Start: dayStart.UTC().Format(time.RFC3339),
		End:   dayStart.AddDate(0, 0, 1).UTC().Format(time.RFC3339),
	})
	if err != nil {
		return TodayView{}, err
	}
	if events == nil {
		events = []schedule.EventOccurrence{}
	}
	plannerDay := planner.DayPlan{Date: today, Blocks: []planner.Block{}, FreeMin: 1440, Earliest: -1, Latest: -1}
	if s.rt.Planner != nil {
		if day, err := s.rt.Planner.ListDay(today); err == nil {
			plannerDay = day
		}
	}
	overview, err := s.rt.Business.Overview()
	if err != nil {
		return TodayView{}, err
	}
	var journalEntry *journal.Entry
	if entry, err := s.rt.Journal.GetEntryByDate(today); err == nil {
		journalEntry = &entry
	}
	goalsActive, goalsDueSoon := 0, 0
	goalsList := []goals.Goal{}
	if s.rt.Goals != nil {
		if gs, err := s.rt.Goals.Summary(today); err == nil {
			goalsActive, goalsDueSoon = gs.Active, gs.DueSoon
		}
		if list, err := s.rt.Goals.ListGoals(goals.GoalFilter{Status: "active"}); err == nil {
			if len(list) > 3 {
				list = list[:3]
			}
			if list != nil {
				goalsList = list
			}
		}
	}
	focusToday := TodayFocus{Date: today}
	var focusActive *focus.FocusSession
	if s.rt.Focus != nil {
		if fs, err := s.rt.Focus.TodaySummary(today); err == nil {
			focusToday = TodayFocus{
				Date:               fs.Date,
				Minutes:            fs.FocusMinutes,
				Sessions:           fs.Sessions,
				Completed:          fs.Completed,
				Cancelled:          fs.Cancelled,
				BestSessionMinutes: fs.BestSessionMinutes,
				CurrentStreakDays:  fs.CurrentStreakDays,
			}
			focusActive = fs.Active
		}
	}
	moneyToday := MoneyToday{BaseCurrency: "USD", ActiveBudgets: []money.BudgetStatus{}, UpcomingSubscriptions: []money.Subscription{}}
	if s.rt.Money != nil {
		if mo, err := s.rt.Money.Overview(); err == nil {
			moneyToday = MoneyToday{
				BaseCurrency: mo.BaseCurrency, NetWorth: mo.NetWorth, MonthIncome: mo.MonthIncome,
				MonthExpense: mo.MonthExpense, MonthNet: mo.MonthNet, ActiveBudgets: mo.ActiveBudgets,
				BudgetAlertCount: mo.BudgetAlertCount, UpcomingSubscriptions: mo.UpcomingSubscriptions,
				SubscriptionMonthly: mo.SubscriptionMonthly, PlanNext7Expense: mo.PlanNext7Expense,
			}
		}
	}
	return TodayView{
		Today:             today,
		FocusActive:       focusActive,
		FocusToday:        focusToday,
		ActiveProjects:    byStatus["active"],
		PausedProjects:    byStatus["paused"],
		DueToday:          counts.DueToday,
		Overdue:           counts.Overdue,
		OpenTodos:         counts.Open,
		CompletedToday:    counts.CompletedToday,
		Focus:             focusTasks,
		Projects:          active,
		BestStreak:        habitBoard.BestStreak,
		Habits:            habitBoard.Entries,
		HabitsDone:        habitBoard.DoneCount,
		HabitsTotal:       habitBoard.Total,
		Events:            events,
		PlannerDay:        plannerDay,
		Journal:           journalEntry,
		GoalsActive:       goalsActive,
		GoalsDueSoon:      goalsDueSoon,
		Goals:             goalsList,
		IncomeThisMonth:   overview.Revenue,
		ExpensesThisMonth: overview.Expenses,
		ProfitThisMonth:   overview.Profit,
		Currency:          overview.Currency,
		Money:             moneyToday,
	}, nil
}
