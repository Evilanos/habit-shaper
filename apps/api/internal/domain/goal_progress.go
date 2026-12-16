package domain

// GoalProgress is the derived part of a goal: never stored, always computed
// from the linked habit's log history.
type GoalProgress struct {
	// Days is the habit's current streak.
	Days int
	// Rate is 0..1, or nil when the goal has no day target. A goal with only a
	// deadline has no meaningful completion fraction.
	Rate *float64
	// AchievedOn is the first day, on or after the goal was set, on which the
	// streak reached the target. Nil while the target has never been reached.
	AchievedOn *Date
}

// ComputeGoalProgress derives everything about a goal from its habit's logs.
//
// Achievement is a fact about history, not about today: "the streak reached
// the target on some day since the goal was set". Because history only grows
// when time passes or a day is logged, a later relapse cannot undo it — a
// relapse ends the current streak but cannot change the days before it. Only
// correcting the record (removing a wrongly logged day) can, which is right:
// the achievement was never real.
//
// Deriving it means reads never write: a break-habit goal is reached by time
// passing, with no request to hang a write on.
func ComputeGoalProgress(in StreakInput, setOn Date, targetDays *int) GoalProgress {
	p := GoalProgress{Days: ComputeStats(in).CurrentStreak}
	if targetDays == nil || *targetDays <= 0 {
		return p
	}
	r := min(1, float64(p.Days)/float64(*targetDays))
	p.Rate = &r
	p.AchievedOn = firstDayReaching(in, setOn, *targetDays)
	if p.AchievedOn != nil {
		// A reached goal shows as complete even after the streak has ended.
		one := 1.0
		p.Rate = &one
	}
	return p
}

// firstDayReaching walks each day from setOn to today and returns the first
// one whose streak — as it stood at the start of that day, before any slip
// logged on it — met the target.
//
// "Start of the day" matters for break habits: a relapse logged on the very
// day a goal is set must not erase the clean days banked before it.
func firstDayReaching(in StreakInput, setOn Date, target int) *Date {
	if setOn > in.Today {
		return nil
	}
	dates := relevantDates(in)
	logged := make(map[Date]struct{}, len(dates))
	for _, d := range dates {
		logged[d] = struct{}{}
	}

	for day := setOn; day <= in.Today; day++ {
		if streakAtStartOf(in.Type, logged, dates, in.CreatedOn, day) >= target {
			d := day
			return &d
		}
	}
	return nil
}

// streakAtStartOf is the streak a user would see on `day` before acting on it:
// for a build habit, the run including `day` if it is checked (or the run up
// to yesterday if not); for a break habit, the clean days since the last
// relapse strictly before `day`.
func streakAtStartOf(t HabitType, logged map[Date]struct{}, sorted []Date, createdOn, day Date) int {
	if t == HabitBuild {
		return buildCurrentStreak(logged, day)
	}
	anchor := createdOn
	for _, d := range sorted {
		if d >= day {
			break
		}
		anchor = d
	}
	return max(0, day.DaysSince(anchor))
}
