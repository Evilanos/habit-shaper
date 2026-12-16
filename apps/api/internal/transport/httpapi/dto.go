package httpapi

import (
	"time"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

// The JSON contract. It is mirrored in apps/web/src/api/types.ts and described
// in docs/04-api-contract.md; change all three together.

type userDTO struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	DisplayName *string   `json:"displayName"`
	Timezone    string    `json:"timezone"`
	Locale      string    `json:"locale"`
	CreatedAt   time.Time `json:"createdAt"`
}

type authDTO struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      userDTO   `json:"user"`
}

type logDTO struct {
	ID      int64            `json:"id"`
	HabitID int64            `json:"habitId"`
	Date    domain.Date      `json:"date"`
	Status  domain.LogStatus `json:"status"`
	Note    *string          `json:"note"`
	Amount  *int             `json:"amount"`
}

type habitDTO struct {
	ID           int64            `json:"id"`
	Name         string           `json:"name"`
	Type         domain.HabitType `json:"type"`
	Description  *string          `json:"description"`
	Color        *string          `json:"color"`
	Icon         *string          `json:"icon"`
	CreatedOn    domain.Date      `json:"createdOn"`
	ArchivedAt   *time.Time       `json:"archivedAt"`
	CreatedAt    time.Time        `json:"createdAt"`
	ReminderTime *string          `json:"reminderTime"`
	Schedule     scheduleDTO      `json:"schedule"`
	Target       *targetDTO       `json:"target"`
	TodayLog     *logDTO          `json:"todayLog"`
	Stats        domain.Stats     `json:"stats"`
}

// scheduleDTO lists weekdays (Monday = 0) instead of the stored bitmask, and
// is the same shape the client sends back.
type scheduleDTO struct {
	Kind    domain.ScheduleKind `json:"kind"`
	Days    []int               `json:"days"`
	PerWeek *int                `json:"perWeek"`
}

func toSchedule(s domain.Schedule) scheduleDTO {
	n := s.Normalized()
	out := scheduleDTO{Kind: n.Kind, Days: []int{}}
	if n.Kind == domain.ScheduleWeekly {
		per := n.PerWeek
		out.PerWeek = &per
		return out
	}
	for d := 0; d < 7; d++ {
		if n.Days&(1<<d) != 0 {
			out.Days = append(out.Days, d)
		}
	}
	return out
}

type targetDTO struct {
	Amount int    `json:"amount"`
	Unit   string `json:"unit"`
}

func toTarget(q *domain.Quantity) *targetDTO {
	if q == nil {
		return nil
	}
	return &targetDTO{Amount: q.Amount, Unit: q.Unit}
}

type goalDTO struct {
	ID           int64             `json:"id"`
	HabitID      int64             `json:"habitId"`
	HabitName    string            `json:"habitName"`
	HabitType    domain.HabitType  `json:"habitType"`
	Title        string            `json:"title"`
	Description  *string           `json:"description"`
	TargetDays   *int              `json:"targetDays"`
	TargetDate   *domain.Date      `json:"targetDate"`
	Status       domain.GoalStatus `json:"status"`
	ProgressDays int               `json:"progressDays"`
	ProgressRate *float64          `json:"progressRate"`
	AchievedOn   *domain.Date      `json:"achievedOn"`
	StreakUnit   string            `json:"streakUnit"`
	CreatedOn    domain.Date       `json:"createdOn"`
	CreatedAt    time.Time         `json:"createdAt"`
}

type insightDayDTO struct {
	Date    domain.Date `json:"date"`
	Tracked int         `json:"tracked"`
	Done    int         `json:"done"`
	Rate    float64     `json:"rate"`
}

type habitInsightDTO struct {
	HabitID       int64            `json:"habitId"`
	Name          string           `json:"name"`
	Type          domain.HabitType `json:"type"`
	Color         *string          `json:"color"`
	Icon          *string          `json:"icon"`
	Unit          string           `json:"unit"`
	TrackedDays   int              `json:"trackedDays"`
	DoneDays      int              `json:"doneDays"`
	Rate          float64          `json:"rate"`
	CurrentStreak int              `json:"currentStreak"`
	LongestStreak int              `json:"longestStreak"`
}

type insightsDTO struct {
	From          domain.Date       `json:"from"`
	To            domain.Date       `json:"to"`
	OverallRate   float64           `json:"overallRate"`
	PerfectDays   int               `json:"perfectDays"`
	TotalDone     int               `json:"totalDone"`
	ActiveHabits  int               `json:"activeHabits"`
	BestStreak    int               `json:"bestStreak"`
	BestStreakFor *string           `json:"bestStreakFor"`
	Days          []insightDayDTO   `json:"days"`
	Habits        []habitInsightDTO `json:"habits"`
}

func toUser(u domain.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Timezone: u.Timezone, Locale: u.Locale, CreatedAt: u.CreatedAt}
}

func toAuth(a service.AuthResult) authDTO {
	return authDTO{Token: a.Token, ExpiresAt: a.ExpiresAt, User: toUser(a.User)}
}

func toLog(l domain.HabitLog) logDTO {
	return logDTO{ID: l.ID, HabitID: l.HabitID, Date: l.Date, Status: l.Status, Note: l.Note, Amount: l.Amount}
}

func toHabit(v service.HabitView) habitDTO {
	d := habitDTO{
		ID: v.ID, Name: v.Name, Type: v.Type, Description: v.Description, Color: v.Color, Icon: v.Icon,
		CreatedOn: v.CreatedOn, ArchivedAt: v.ArchivedAt, CreatedAt: v.CreatedAt, Stats: v.Stats,
		ReminderTime: v.ReminderTime, Schedule: toSchedule(v.Schedule), Target: toTarget(v.Target),
	}
	if v.TodayLog != nil {
		l := toLog(*v.TodayLog)
		d.TodayLog = &l
	}
	return d
}

func toGoal(v service.GoalView) goalDTO {
	return goalDTO{
		ID: v.ID, HabitID: v.HabitID, HabitName: v.HabitName, HabitType: v.HabitType,
		Title: v.Title, Description: v.Description, TargetDays: v.TargetDays, TargetDate: v.TargetDate,
		Status: v.Status, ProgressDays: v.Progress.Days, ProgressRate: v.Progress.Rate,
		AchievedOn: v.Progress.AchievedOn, CreatedOn: v.CreatedOn, CreatedAt: v.CreatedAt,
		StreakUnit: v.HabitSchedule.StreakUnit(),
	}
}

func toInsights(in service.Insights) insightsDTO {
	out := insightsDTO{
		From: in.From, To: in.To, OverallRate: in.OverallRate, PerfectDays: in.PerfectDays,
		TotalDone: in.TotalDone, ActiveHabits: in.ActiveHabits, BestStreak: in.BestStreak,
		Days: make([]insightDayDTO, len(in.Days)), Habits: make([]habitInsightDTO, len(in.Habits)),
	}
	if in.BestStreakFor != "" {
		out.BestStreakFor = &in.BestStreakFor
	}
	for i, d := range in.Days {
		out.Days[i] = insightDayDTO{Date: d.Date, Tracked: d.Tracked, Done: d.Done, Rate: d.Rate}
	}
	for i, h := range in.Habits {
		out.Habits[i] = habitInsightDTO{
			HabitID: h.Habit.ID, Name: h.Habit.Name, Type: h.Habit.Type, Color: h.Habit.Color, Icon: h.Habit.Icon,
			Unit:        h.Unit,
			TrackedDays: h.TrackedDays, DoneDays: h.DoneDays, Rate: h.Rate,
			CurrentStreak: h.CurrentStreak, LongestStreak: h.LongestStreak,
		}
	}
	return out
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
