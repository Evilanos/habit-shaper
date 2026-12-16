package service

import (
	"context"
	"math"

	"github.com/habitshaper/api/internal/domain"
)

const (
	defaultInsightDays = 30
	minInsightDays     = 7
	maxInsightDays     = 90
)

// InsightDay summarises one calendar day across every active habit.
type InsightDay struct {
	Date domain.Date
	// Tracked is how many habits existed on this day; Done is how many of
	// them went well (completed for build, clean for break).
	Tracked int
	Done    int
	Rate    float64
}

type HabitInsight struct {
	Habit domain.Habit
	// Unit is "days", or "weeks" for a weekly habit, whose TrackedDays and
	// DoneDays then count weeks.
	Unit          string
	TrackedDays   int
	DoneDays      int
	Rate          float64
	CurrentStreak int
	LongestStreak int
}

type Insights struct {
	From, To      domain.Date
	Days          []InsightDay
	Habits        []HabitInsight
	OverallRate   float64
	PerfectDays   int
	TotalDone     int
	ActiveHabits  int
	BestStreak    int
	BestStreakFor string
}

type InsightService struct {
	habits HabitRepository
	logs   LogRepository
	clock  Clock
}

func NewInsightService(habits HabitRepository, logs LogRepository, clock Clock) *InsightService {
	return &InsightService{habits: habits, logs: logs, clock: clock}
}

// Summary scores every active habit over the `days` days ending on today.
// A habit only counts on days it existed, so a habit created yesterday does
// not drag last month's rate down.
func (s *InsightService) Summary(ctx context.Context, userID int64, today domain.Date, days int) (Insights, error) {
	if err := checkToday(s.clock, today); err != nil {
		return Insights{}, err
	}
	if days == 0 {
		days = defaultInsightDays
	}
	if days < minInsightDays || days > maxInsightDays {
		return Insights{}, domain.NewValidation(map[string]string{"days": "Choose between 7 and 90 days"})
	}

	from := today.AddDays(-(days - 1))
	out := Insights{From: from, To: today, Days: make([]InsightDay, days)}
	for i := range out.Days {
		out.Days[i].Date = from.AddDays(i)
	}

	habits, err := s.habits.List(ctx, userID, false)
	if err != nil || len(habits) == 0 {
		out.Habits = []HabitInsight{}
		return out, err
	}
	ids := make([]int64, len(habits))
	for i, h := range habits {
		ids[i] = h.ID
	}
	// Full history: longest streaks look beyond the window.
	logs, err := s.logs.ListForHabits(ctx, userID, ids, LogRange{})
	if err != nil {
		return Insights{}, err
	}
	byHabit := groupLogs(logs)

	tracked, done := 0, 0
	for _, h := range habits {
		hl := byHabit[h.ID]
		logged := make(map[domain.Date]struct{}, len(hl))
		for _, l := range hl {
			if l.Status == domain.StatusFor(h.Type) {
				logged[l.Date] = struct{}{}
			}
		}

		hi := HabitInsight{Habit: h, Unit: h.Schedule.StreakUnit()}
		stats := domain.ComputeStats(h.StreakInput(today, hl))
		hi.CurrentStreak, hi.LongestStreak = stats.CurrentStreak, stats.LongestStreak

		if hi.Unit == "weeks" {
			// A weekly habit has no "day" to be on track for; it is scored per
			// week and kept out of the daily series and the day-based totals.
			hi.TrackedDays, hi.DoneDays = weeksMet(h, logged, from, today)
			hi.Rate = ratio(hi.DoneDays, hi.TrackedDays)
			out.Habits = append(out.Habits, hi)
			continue
		}

		for i := range out.Days {
			day := &out.Days[i]
			// Days before the habit existed, and a weekday habit's days off,
			// are not days it could have been on track for.
			if day.Date < h.CreatedOn || (h.Type == domain.HabitBuild && !h.Schedule.ScheduledOn(day.Date)) {
				continue
			}
			day.Tracked++
			hi.TrackedDays++
			if domain.DoneOn(h.Type, logged, day.Date) {
				day.Done++
				hi.DoneDays++
			}
		}
		hi.Rate = ratio(hi.DoneDays, hi.TrackedDays)
		// "Best run" compares days with days; a 4-week run is not a 4-day one.
		if hi.LongestStreak > out.BestStreak {
			out.BestStreak, out.BestStreakFor = hi.LongestStreak, h.Name
		}

		tracked += hi.TrackedDays
		done += hi.DoneDays
		out.Habits = append(out.Habits, hi)
	}

	for i := range out.Days {
		day := &out.Days[i]
		day.Rate = ratio(day.Done, day.Tracked)
		if day.Tracked > 0 && day.Done == day.Tracked {
			out.PerfectDays++
		}
	}
	out.ActiveHabits = len(habits)
	out.TotalDone = done
	out.OverallRate = ratio(done, tracked)
	return out, nil
}

// weeksMet counts the weeks of [from, today] a weekly habit was tracked in and
// how many met the target. The current week counts only once met: an
// unfinished week is not a failed one.
func weeksMet(h domain.Habit, logged map[domain.Date]struct{}, from, today domain.Date) (tracked, met int) {
	target := max(1, h.Schedule.PerWeek)
	start := domain.WeekStart(max(from, h.CreatedOn))
	thisWeek := domain.WeekStart(today)
	for w := start; w <= thisWeek; w = w.AddDays(7) {
		n := 0
		for d := w; d < w.AddDays(7) && d <= today; d++ {
			if _, ok := logged[d]; ok {
				n++
			}
		}
		if w == thisWeek && n < target {
			continue
		}
		tracked++
		if n >= target {
			met++
		}
	}
	return tracked, met
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return math.Round(float64(n)/float64(d)*10000) / 10000
}
