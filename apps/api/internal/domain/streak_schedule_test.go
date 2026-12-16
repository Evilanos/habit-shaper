package domain

import "testing"

// Calendar used throughout: 2026-12-07 is a Monday.
//   Mon 07  Tue 08  Wed 09  Thu 10  Fri 11  Sat 12  Sun 13
//   Mon 14  Tue 15  Wed 16  Thu 17  Fri 18  Sat 19  Sun 20

var monFri = Schedule{Kind: ScheduleWeekdays, Days: 0b0011111}

func buildOn(s Schedule, today, created string, dates ...string) Stats {
	return ComputeStats(StreakInput{Type: HabitBuild, Today: d(today), CreatedOn: d(created),
		Logs: logs(LogCompleted, dates...), Schedule: s})
}

func TestWeekdaysSkipsDaysOff(t *testing.T) {
	// Thu, Fri, then the weekend off, then Monday: a 3-day streak, not broken.
	s := buildOn(monFri, "2026-12-14", "2026-12-01", "2026-12-10", "2026-12-11", "2026-12-14")
	if s.CurrentStreak != 3 || s.StreakUnit != "days" || !s.ScheduledToday {
		t.Fatalf("Thu+Fri+Mon across a weekend: %+v", s)
	}

	// Saturday: not scheduled, not part of today's plan, streak untouched.
	sat := buildOn(monFri, "2026-12-12", "2026-12-01", "2026-12-10", "2026-12-11")
	if sat.CurrentStreak != 2 || sat.ScheduledToday {
		t.Fatalf("Saturday: %+v", sat)
	}

	// A log on a day off is an extra; it neither counts nor bridges a gap.
	extra := buildOn(monFri, "2026-12-14", "2026-12-01", "2026-12-10", "2026-12-12", "2026-12-14")
	if extra.CurrentStreak != 1 {
		t.Fatalf("Friday was missed; Saturday's extra must not bridge it: %+v", extra)
	}
}

func TestWeekdaysTodayIsUnfinished(t *testing.T) {
	// Monday morning, not yet checked: Friday's streak is still alive.
	s := buildOn(monFri, "2026-12-14", "2026-12-01", "2026-12-10", "2026-12-11")
	if s.CurrentStreak != 2 || s.LongestStreak != 2 {
		t.Fatalf("unchecked Monday broke the streak: %+v", s)
	}
}

func TestWeekdaysWeeklyWindowCountsScheduledDaysOnly(t *testing.T) {
	// Window Tue 08 .. Mon 14 holds five scheduled days (Tue–Fri, Mon).
	s := buildOn(monFri, "2026-12-14", "2026-12-01", "2026-12-08", "2026-12-10", "2026-12-14")
	if s.WeeklyWindowDays != 5 || s.WeeklyCompletedDays != 3 || s.WeeklyMissedDays != 2 {
		t.Fatalf("window: %+v", s)
	}
	// Created on a Saturday and scored that Sunday: no scheduled day yet.
	empty := buildOn(monFri, "2026-12-13", "2026-12-12")
	if empty.WeeklyWindowDays != 0 || empty.WeeklyCompletionRate != 0 {
		t.Fatalf("no scheduled days yet: %+v", empty)
	}
}

func TestWeeklyTargetStreakInWeeks(t *testing.T) {
	three := Schedule{Kind: ScheduleWeekly, PerWeek: 3}

	// Week of 07: 3 days (met). Week of 14: 1 so far, and it is Wednesday.
	s := buildOn(three, "2026-12-16", "2026-11-30",
		"2026-12-07", "2026-12-09", "2026-12-11", "2026-12-15")
	if s.CurrentStreak != 1 || s.StreakUnit != "weeks" {
		t.Fatalf("the unfinished current week must not break last week's: %+v", s)
	}
	if s.WeeklyCompletedDays != 1 || s.WeeklyWindowDays != 3 || !s.ScheduledToday {
		t.Fatalf("this week's tally: %+v", s)
	}

	// Meeting the target this week extends the streak to 2.
	met := buildOn(three, "2026-12-16", "2026-11-30",
		"2026-12-07", "2026-12-09", "2026-12-11", "2026-12-14", "2026-12-15", "2026-12-16")
	if met.CurrentStreak != 2 || met.WeeklyCompletionRate != 1 {
		t.Fatalf("met this week: %+v", met)
	}

	// Target already met before today: no longer part of today's plan.
	done := buildOn(three, "2026-12-17", "2026-11-30", "2026-12-14", "2026-12-15", "2026-12-16")
	if done.ScheduledToday {
		t.Fatalf("target met on Wednesday; Thursday should be free: %+v", done)
	}

	// A week that fell short breaks the run.
	broken := buildOn(three, "2026-12-16", "2026-11-23",
		"2026-11-30", "2026-12-01", "2026-12-02", // met
		"2026-12-07",                             // short
		"2026-12-14", "2026-12-15", "2026-12-16") // met
	if broken.CurrentStreak != 1 || broken.LongestStreak != 1 {
		t.Fatalf("a short week must break the run: %+v", broken)
	}
}

func TestWeeklyCreationWeekIsNotHeldAgainstTheHabit(t *testing.T) {
	// Created Saturday 12th with 3/week: that week can't be met, yet the
	// following week (met) is a 1-week streak, and nothing counts as broken.
	s := buildOn(Schedule{Kind: ScheduleWeekly, PerWeek: 3}, "2026-12-20", "2026-12-12",
		"2026-12-14", "2026-12-16", "2026-12-18")
	if s.CurrentStreak != 1 || s.LongestStreak != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestScheduleDoesNotAffectBreakHabits(t *testing.T) {
	s := ComputeStats(StreakInput{Type: HabitBreak, Today: d("2026-12-14"), CreatedOn: d("2026-12-01"),
		Logs: logs(LogRelapsed, "2026-12-10"), Schedule: monFri})
	if s.CurrentStreak != 4 || s.StreakUnit != "days" || !s.ScheduledToday {
		t.Fatalf("break habits are always daily: %+v", s)
	}
}

func TestGoalAchievementFollowsTheSchedule(t *testing.T) {
	in := StreakInput{Type: HabitBuild, Today: d("2026-12-16"), CreatedOn: d("2026-11-30"),
		Schedule: Schedule{Kind: ScheduleWeekly, PerWeek: 2},
		Logs:     logs(LogCompleted, "2026-12-01", "2026-12-03", "2026-12-08", "2026-12-09")}
	// Two weeks met: a 2-week target is reached on the day the second week was.
	p := ComputeGoalProgress(in, d("2026-11-30"), intp(2))
	if p.Days != 2 || p.AchievedOn == nil || p.AchievedOn.String() != "2026-12-09" {
		t.Fatalf("weekly goal: %+v (achievedOn %v)", p, p.AchievedOn)
	}
}

func TestScheduleHelpers(t *testing.T) {
	if !(Schedule{}).ScheduledOn(d("2026-12-13")) || (Schedule{}).StreakUnit() != "days" {
		t.Fatalf("the zero schedule must behave as daily")
	}
	if monFri.ScheduledOn(d("2026-12-13")) || !monFri.ScheduledOn(d("2026-12-11")) {
		t.Fatalf("Mon–Fri mask is wrong")
	}
	if WeekStart(d("2026-12-13")).String() != "2026-12-07" || WeekStart(d("2026-12-14")).String() != "2026-12-14" {
		t.Fatalf("WeekStart must return Monday")
	}
}
