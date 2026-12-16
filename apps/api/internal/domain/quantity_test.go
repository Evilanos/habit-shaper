package domain

import "testing"

func amount(n int) *int { return &n }

func TestLogStatusForAmount(t *testing.T) {
	water := Habit{Type: HabitBuild, Target: &Quantity{Amount: 2000, Unit: "ml"}}
	cases := []struct {
		amount *int
		want   LogStatus
	}{
		{amount(500), LogPartial},
		{amount(1999), LogPartial},
		{amount(2000), LogCompleted},
		{amount(2500), LogCompleted},
		{nil, LogPartial},
	}
	for _, c := range cases {
		if got := water.LogStatusFor(c.amount); got != c.want {
			t.Errorf("amount %v: %s, want %s", c.amount, got, c.want)
		}
	}
	if (Habit{Type: HabitBuild}).LogStatusFor(nil) != LogCompleted {
		t.Errorf("a plain habit's check-in must be completed")
	}
	if (Habit{Type: HabitBreak}).LogStatusFor(nil) != LogRelapsed {
		t.Errorf("a break habit's log must be a relapse")
	}
}

func TestPartialDaysDoNotCount(t *testing.T) {
	// Mon done, Tue partial, Wed done: the partial day breaks the run.
	logs := []HabitLog{
		{Date: d("2026-12-07"), Status: LogCompleted},
		{Date: d("2026-12-08"), Status: LogPartial},
		{Date: d("2026-12-09"), Status: LogCompleted},
	}
	s := ComputeStats(StreakInput{Type: HabitBuild, Today: d("2026-12-09"), CreatedOn: d("2026-12-01"), Logs: logs})
	if s.CurrentStreak != 1 || s.WeeklyCompletedDays != 2 {
		t.Fatalf("a partial day counted as done: %+v", s)
	}

	// Today partial is still "unfinished", not missed: yesterday's run survives.
	today := []HabitLog{{Date: d("2026-12-08"), Status: LogCompleted}, {Date: d("2026-12-09"), Status: LogPartial}}
	s = ComputeStats(StreakInput{Type: HabitBuild, Today: d("2026-12-09"), CreatedOn: d("2026-12-01"), Logs: today})
	if s.CurrentStreak != 1 {
		t.Fatalf("a partial today broke yesterday's streak: %+v", s)
	}
}
