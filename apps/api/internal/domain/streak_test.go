package domain

import "testing"

func d(s string) Date { return MustParseDate(s) }

func logs(status LogStatus, dates ...string) []HabitLog {
	out := make([]HabitLog, len(dates))
	for i, s := range dates {
		out[i] = HabitLog{Date: d(s), Status: status}
	}
	return out
}

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	for _, bad := range []string{"2026-02-30", "2026-13-01", "2026-1-01", "not-a-date", ""} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) accepted an invalid date", bad)
		}
	}
	got := d("2026-03-01")
	if got.String() != "2026-03-01" {
		t.Fatalf("round trip = %s", got)
	}
	if got.AddDays(-1).String() != "2026-02-28" {
		t.Fatalf("AddDays(-1) = %s", got.AddDays(-1))
	}
	if d("2026-12-14").Weekday() != 0 { // a Monday
		t.Fatalf("Weekday of a Monday = %d", d("2026-12-14").Weekday())
	}
}

func TestBuildStreak(t *testing.T) {
	cases := []struct {
		name             string
		today, created   string
		dates            []string
		current, longest int
		done, window     int
	}{
		{"unfinished today keeps yesterday's run", "2026-06-04", "2026-05-01",
			[]string{"2026-06-01", "2026-06-02", "2026-06-03"}, 3, 3, 3, 7},
		{"gap breaks the run", "2026-06-04", "2026-05-01",
			[]string{"2026-06-01", "2026-06-02", "2026-06-04"}, 1, 2, 3, 7},
		{"created today and done", "2026-06-04", "2026-06-04",
			[]string{"2026-06-04"}, 1, 1, 1, 1},
		{"created two days ago, done twice", "2026-06-04", "2026-06-02",
			[]string{"2026-06-03", "2026-06-04"}, 2, 2, 2, 3},
		{"future and duplicate rows ignored", "2026-06-04", "2026-05-01",
			[]string{"2026-06-04", "2026-06-04", "2026-06-05"}, 1, 1, 1, 7},
		{"no logs at all", "2026-06-04", "2026-05-01", nil, 0, 0, 0, 7},
		{"past best survives", "2026-06-10", "2026-05-01",
			[]string{"2026-05-01", "2026-05-02", "2026-05-03", "2026-05-04", "2026-06-10"}, 1, 4, 1, 7},
		{"created after scored day falls back to full week", "2026-06-01", "2026-06-04",
			nil, 0, 0, 0, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := ComputeStats(StreakInput{Type: HabitBuild, Today: d(c.today), CreatedOn: d(c.created),
				Logs: logs(LogCompleted, c.dates...)})
			if s.CurrentStreak != c.current || s.LongestStreak != c.longest {
				t.Errorf("streak = %d/%d, want %d/%d", s.CurrentStreak, s.LongestStreak, c.current, c.longest)
			}
			if s.WeeklyCompletedDays != c.done || s.WeeklyWindowDays != c.window {
				t.Errorf("weekly = %d/%d, want %d/%d", s.WeeklyCompletedDays, s.WeeklyWindowDays, c.done, c.window)
			}
			if s.WeeklyCompletedDays+s.WeeklyMissedDays != s.WeeklyWindowDays {
				t.Errorf("completed + missed != window")
			}
			if s.LastRelapseDate != nil {
				t.Errorf("build habit reported a relapse")
			}
		})
	}
}

func TestBuildIgnoresRelapsedRows(t *testing.T) {
	s := ComputeStats(StreakInput{Type: HabitBuild, Today: d("2026-06-04"), CreatedOn: d("2026-05-01"),
		Logs: logs(LogRelapsed, "2026-06-04")})
	if s.CurrentStreak != 0 {
		t.Fatalf("a relapsed row counted toward a build streak")
	}
}

func TestBreakStreak(t *testing.T) {
	cases := []struct {
		name             string
		today, created   string
		dates            []string
		current, longest int
		clean, window    int
	}{
		{"created today, clean", "2026-06-04", "2026-06-04", nil, 0, 0, 1, 1},
		{"created yesterday, clean", "2026-06-04", "2026-06-03", nil, 1, 1, 2, 2},
		{"relapse yesterday", "2026-06-04", "2026-05-01", []string{"2026-06-03"}, 1, 33, 6, 7},
		{"relapse today", "2026-06-04", "2026-05-01", []string{"2026-06-04"}, 0, 34, 6, 7},
		// 30 days old, relapses 20 and 2 days ago: gaps 10, 17, 2.
		{"longest gap between relapses", "2026-06-30", "2026-05-31",
			[]string{"2026-06-10", "2026-06-28"}, 2, 17, 6, 7},
		{"consecutive relapses enclose nothing", "2026-06-04", "2026-06-02",
			[]string{"2026-06-02", "2026-06-03"}, 1, 1, 1, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := ComputeStats(StreakInput{Type: HabitBreak, Today: d(c.today), CreatedOn: d(c.created),
				Logs: logs(LogRelapsed, c.dates...)})
			if s.CurrentStreak != c.current || s.LongestStreak != c.longest {
				t.Errorf("streak = %d/%d, want %d/%d", s.CurrentStreak, s.LongestStreak, c.current, c.longest)
			}
			if s.WeeklyCompletedDays != c.clean || s.WeeklyWindowDays != c.window {
				t.Errorf("weekly = %d/%d, want %d/%d", s.WeeklyCompletedDays, s.WeeklyWindowDays, c.clean, c.window)
			}
			if s.WeeklyCompletedDays+s.WeeklyMissedDays != s.WeeklyWindowDays {
				t.Errorf("clean + relapses != window")
			}
		})
	}
}

func TestRateIsRounded(t *testing.T) {
	s := ComputeStats(StreakInput{Type: HabitBuild, Today: d("2026-06-07"), CreatedOn: d("2026-01-01"),
		Logs: logs(LogCompleted, "2026-06-05", "2026-06-06", "2026-06-07")})
	if s.WeeklyCompletionRate != 0.4286 {
		t.Fatalf("rate = %v, want 0.4286", s.WeeklyCompletionRate)
	}
}

func intp(n int) *int { return &n }

func TestGoalProgressRate(t *testing.T) {
	in := StreakInput{Type: HabitBuild, Today: d("2026-06-10"), CreatedOn: d("2026-06-01"),
		Logs: logs(LogCompleted, "2026-06-07", "2026-06-08", "2026-06-09", "2026-06-10")}

	p := ComputeGoalProgress(in, d("2026-06-01"), intp(10))
	if p.Days != 4 || p.Rate == nil || *p.Rate != 0.4 || p.AchievedOn != nil {
		t.Fatalf("4 of 10: %+v", p)
	}
	if ComputeGoalProgress(in, d("2026-06-01"), nil).Rate != nil {
		t.Fatalf("a goal without a target got a rate")
	}
}

func TestGoalAchievementIsDerivedFromHistory(t *testing.T) {
	setOn := d("2026-06-01")

	t.Run("build: reached on the day the run hit the target", func(t *testing.T) {
		in := StreakInput{Type: HabitBuild, Today: d("2026-06-10"), CreatedOn: d("2026-05-01"),
			Logs: logs(LogCompleted, "2026-06-02", "2026-06-03", "2026-06-04")}
		p := ComputeGoalProgress(in, setOn, intp(3))
		if p.AchievedOn == nil || p.AchievedOn.String() != "2026-06-04" {
			t.Fatalf("achievedOn = %v, want 2026-06-04", p.AchievedOn)
		}
		// The run has since ended, but the goal stays reached and shows complete.
		if p.Days != 0 || *p.Rate != 1 {
			t.Fatalf("after the run ended: %+v", p)
		}
	})

	t.Run("build: a run that never reached the target", func(t *testing.T) {
		in := StreakInput{Type: HabitBuild, Today: d("2026-06-10"), CreatedOn: d("2026-05-01"),
			Logs: logs(LogCompleted, "2026-06-02", "2026-06-03", "2026-06-05")}
		if p := ComputeGoalProgress(in, setOn, intp(3)); p.AchievedOn != nil {
			t.Fatalf("achieved without three days in a row: %v", p.AchievedOn)
		}
	})

	t.Run("build: a streak already running when the goal was set counts", func(t *testing.T) {
		in := StreakInput{Type: HabitBuild, Today: d("2026-06-01"), CreatedOn: d("2026-05-01"),
			Logs: logs(LogCompleted, "2026-05-29", "2026-05-30", "2026-05-31")}
		// Today unchecked: yesterday's run of 3 is still alive and meets the target.
		if p := ComputeGoalProgress(in, setOn, intp(3)); p.AchievedOn == nil || p.AchievedOn.String() != "2026-06-01" {
			t.Fatalf("achievedOn = %v", p.AchievedOn)
		}
	})

	t.Run("break: reached by time passing, kept after a relapse", func(t *testing.T) {
		in := StreakInput{Type: HabitBreak, Today: d("2026-06-10"), CreatedOn: d("2026-06-01"),
			Logs: logs(LogRelapsed, "2026-06-09")}
		p := ComputeGoalProgress(in, setOn, intp(5))
		if p.AchievedOn == nil || p.AchievedOn.String() != "2026-06-06" || p.Days != 1 {
			t.Fatalf("break goal: %+v (achievedOn %v)", p, p.AchievedOn)
		}
	})

	t.Run("break: a relapse on the day the goal is set keeps the banked days", func(t *testing.T) {
		in := StreakInput{Type: HabitBreak, Today: d("2026-06-10"), CreatedOn: d("2026-06-01"),
			Logs: logs(LogRelapsed, "2026-06-10")}
		p := ComputeGoalProgress(in, d("2026-06-10"), intp(5))
		if p.AchievedOn == nil || p.AchievedOn.String() != "2026-06-10" {
			t.Fatalf("nine clean days were banked before today's slip: %v", p.AchievedOn)
		}
	})

	t.Run("days before the goal was set do not count", func(t *testing.T) {
		in := StreakInput{Type: HabitBreak, Today: d("2026-06-10"), CreatedOn: d("2026-05-01"),
			Logs: logs(LogRelapsed, "2026-06-01", "2026-06-09")}
		// 31 clean days in May ended before the goal existed; since then the best is 8.
		if p := ComputeGoalProgress(in, d("2026-06-02"), intp(10)); p.AchievedOn != nil {
			t.Fatalf("credited a run that ended before the goal was set: %v", p.AchievedOn)
		}
	})
}
