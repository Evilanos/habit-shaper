package domain

// GoalProgress is the derived part of a goal: never stored, always computed
// from the linked habit's live streak.
type GoalProgress struct {
	Days int
	// Rate is 0..1, or nil when the goal has no day target. A goal with only a
	// deadline has no meaningful completion fraction.
	Rate *float64
}

func ComputeGoalProgress(currentStreak int, targetDays *int) GoalProgress {
	p := GoalProgress{Days: currentStreak}
	if targetDays != nil && *targetDays > 0 {
		r := min(1, float64(currentStreak)/float64(*targetDays))
		p.Rate = &r
	}
	return p
}

// ReachedTarget reports whether a day target has been met. Goals without one
// are never achieved automatically.
func ReachedTarget(progressDays int, targetDays *int) bool {
	return targetDays != nil && *targetDays > 0 && progressDays >= *targetDays
}
