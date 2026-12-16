package domain

// Scoring for build habits on a schedule other than daily. The daily rules in
// streak.go are the special case these generalise; see docs/02-data-model.md.

// weekdayStats scores a habit expected only on some days of the week.
//
// Only scheduled days exist as far as the streak is concerned: a day off
// neither extends nor breaks it, and a log on a day off is an extra that the
// streak ignores. Today, if scheduled but not yet checked, is unfinished, not
// missed — the same rule as daily habits.
func weekdayStats(in StreakInput, logged map[Date]struct{}) Stats {
	s := in.Schedule
	done := func(d Date) bool { _, ok := logged[d]; return ok }

	current := 0
	cursor := in.Today
	if !s.ScheduledOn(cursor) || !done(cursor) {
		cursor = prevScheduled(s, cursor)
	}
	for cursor >= in.CreatedOn && done(cursor) {
		current++
		cursor = prevScheduled(s, cursor)
	}

	longest, run := 0, 0
	for d := in.CreatedOn; d <= in.Today; d++ {
		if !s.ScheduledOn(d) {
			continue
		}
		if done(d) {
			run++
			longest = max(longest, run)
		} else if d != in.Today {
			run = 0
		}
	}

	// The weekly figures cover the scheduled days in the usual trailing
	// window, so "3 of 5 days done" for a Monday–Friday habit.
	windowDays, completed := 0, 0
	span := weeklyWindow(in.CreatedOn, in.Today)
	for off := 0; off < span; off++ {
		d := in.Today.AddDays(-off)
		if s.ScheduledOn(d) {
			windowDays++
			if done(d) {
				completed++
			}
		}
	}

	return Stats{
		CurrentStreak:        current,
		LongestStreak:        max(longest, current),
		WeeklyCompletedDays:  completed,
		WeeklyMissedDays:     windowDays - completed,
		WeeklyCompletionRate: rate(completed, windowDays),
		WeeklyWindowDays:     windowDays,
		StreakUnit:           "days",
		ScheduledToday:       s.ScheduledOn(in.Today),
	}
}

// prevScheduled returns the closest scheduled day strictly before d. A
// weekdays schedule always has at least one day, so this ends within a week.
func prevScheduled(s Schedule, d Date) Date {
	for i := 1; i <= 7; i++ {
		if s.ScheduledOn(d.AddDays(-i)) {
			return d.AddDays(-i)
		}
	}
	return d.AddDays(-7)
}

// weeklyStats scores a habit with a target of PerWeek days in each
// Monday–Sunday week. The streak counts consecutive weeks that met it.
//
// The current week is unfinished until Sunday ends: if it has met the target
// it counts, and if not it does not break the run of earlier weeks. The week
// the habit was created in counts only if it met the target — it may have
// started on a Saturday, so failing it is not held against the habit.
func weeklyStats(in StreakInput, logged map[Date]struct{}) Stats {
	target := max(1, in.Schedule.PerWeek)
	thisWeek := WeekStart(in.Today)
	firstWeek := WeekStart(in.CreatedOn)
	count := func(week Date) int {
		n := 0
		for d := week; d < week.AddDays(7) && d <= in.Today; d++ {
			if _, ok := logged[d]; ok {
				n++
			}
		}
		return n
	}
	met := func(week Date) bool { return count(week) >= target }

	current := 0
	week := thisWeek
	if met(week) {
		current++
	}
	for week = week.AddDays(-7); week >= firstWeek && met(week); week = week.AddDays(-7) {
		current++
	}

	longest, run := 0, 0
	for w := firstWeek; w <= thisWeek; w = w.AddDays(7) {
		switch {
		case met(w):
			run++
			longest = max(longest, run)
		case w != thisWeek:
			run = 0
		}
	}

	doneThisWeek := count(thisWeek)
	_, doneToday := logged[in.Today]
	completed := min(doneThisWeek, target)

	return Stats{
		CurrentStreak:        current,
		LongestStreak:        max(longest, current),
		WeeklyCompletedDays:  completed,
		WeeklyMissedDays:     target - completed,
		WeeklyCompletionRate: rate(completed, target),
		WeeklyWindowDays:     target,
		StreakUnit:           "weeks",
		// Part of today's plan while the week still needs days — or if it
		// was checked today, so today's tally reflects what was done.
		ScheduledToday: doneToday || doneThisWeek < target,
	}
}
