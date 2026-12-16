package domain

import (
	"math"
	"sort"
)

// WeekDays is the length of the trailing window the weekly figures report on.
const WeekDays = 7

// Stats is everything the dashboard shows about one habit on one day.
//
// Build and break habits share the shape with inverted wording: for a break
// habit WeeklyCompletedDays counts clean days and WeeklyMissedDays counts
// relapses. WeeklyCompletedDays + WeeklyMissedDays always equals
// WeeklyWindowDays.
type Stats struct {
	CurrentStreak        int     `json:"currentStreak"`
	LongestStreak        int     `json:"longestStreak"`
	WeeklyCompletedDays  int     `json:"weeklyCompletedDays"`
	WeeklyMissedDays     int     `json:"weeklyMissedDays"`
	WeeklyCompletionRate float64 `json:"weeklyCompletionRate"`
	WeeklyWindowDays     int     `json:"weeklyWindowDays"`
	LastRelapseDate      *Date   `json:"lastRelapseDate"`
	// StreakUnit is "days", or "weeks" for a weekly habit; both streaks and
	// goal targets are counted in it.
	StreakUnit string `json:"streakUnit"`
	// ScheduledToday says whether the habit is part of today's plan: false on
	// a weekday habit's day off, and for a weekly habit whose target was
	// already met before today.
	ScheduledToday bool `json:"scheduledToday"`
}

// StreakInput is all ComputeStats needs. It is deliberately free of any
// database or clock: Today is the user's local calendar day, supplied by the
// client, because that is the only "today" that makes a streak mean what the
// user thinks it means.
type StreakInput struct {
	Type      HabitType
	Today     Date
	CreatedOn Date
	// Logs is the habit's history in any order. Duplicates, future dates and
	// rows carrying the other type's status are tolerated and ignored.
	Logs []HabitLog
	// Schedule applies to build habits only; a break habit is always daily.
	// The zero value is daily.
	Schedule Schedule
}

// ComputeStats scores one habit against one calendar day.
// The rules are specified in docs/02-data-model.md §4.
func ComputeStats(in StreakInput) Stats {
	dates := relevantDates(in)
	set := make(map[Date]struct{}, len(dates))
	for _, d := range dates {
		set[d] = struct{}{}
	}

	if in.Type == HabitBuild {
		switch in.Schedule.kind() {
		case ScheduleWeekdays:
			return weekdayStats(in, set)
		case ScheduleWeekly:
			return weeklyStats(in, set)
		}
	}

	window := weeklyWindow(in.CreatedOn, in.Today)
	logged := countInWindow(set, in.Today, window)

	if in.Type == HabitBuild {
		current := buildCurrentStreak(set, in.Today)
		return Stats{
			CurrentStreak:        current,
			LongestStreak:        max(longestRun(dates), current),
			WeeklyCompletedDays:  logged,
			WeeklyMissedDays:     window - logged,
			WeeklyCompletionRate: rate(logged, window),
			WeeklyWindowDays:     window,
			StreakUnit:           "days",
			ScheduledToday:       true,
		}
	}

	var lastRelapse *Date
	if len(dates) > 0 {
		last := dates[len(dates)-1]
		lastRelapse = &last
	}
	clean := window - logged

	return Stats{
		CurrentStreak:        cleanStreak(lastRelapse, in.CreatedOn, in.Today),
		LongestStreak:        longestClean(dates, in.CreatedOn, in.Today),
		WeeklyCompletedDays:  clean,
		WeeklyMissedDays:     logged,
		WeeklyCompletionRate: rate(clean, window),
		WeeklyWindowDays:     window,
		LastRelapseDate:      lastRelapse,
		StreakUnit:           "days",
		ScheduledToday:       true,
	}
}

// relevantDates returns the scoreable dates, de-duplicated and ascending: the
// status matching the habit type, and not after the day being scored.
func relevantDates(in StreakInput) []Date {
	want := StatusFor(in.Type)
	seen := make(map[Date]struct{}, len(in.Logs))
	out := make([]Date, 0, len(in.Logs))
	for _, l := range in.Logs {
		if l.Status != want || l.Date > in.Today {
			continue
		}
		if _, dup := seen[l.Date]; dup {
			continue
		}
		seen[l.Date] = struct{}{}
		out = append(out, l.Date)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// buildCurrentStreak counts consecutive completed days back from today. When
// today is not logged yet the count starts at yesterday: an unfinished day is
// not a missed day until midnight actually passes.
func buildCurrentStreak(set map[Date]struct{}, today Date) int {
	cursor := today
	if _, ok := set[today]; !ok {
		cursor = today.AddDays(-1)
	}
	streak := 0
	for {
		if _, ok := set[cursor]; !ok {
			return streak
		}
		streak++
		cursor = cursor.AddDays(-1)
	}
}

func longestRun(sorted []Date) int {
	longest, run := 0, 0
	for i, d := range sorted {
		if i > 0 && d.DaysSince(sorted[i-1]) == 1 {
			run++
		} else {
			run = 1
		}
		longest = max(longest, run)
	}
	return longest
}

// cleanStreak is whole days survived since the last relapse, or since creation
// when there has been none. A relapse today and a habit created today both
// read 0: nothing is banked yet. Clamped so it is never negative.
func cleanStreak(lastRelapse *Date, createdOn, today Date) int {
	anchor := createdOn
	if lastRelapse != nil {
		anchor = *lastRelapse
	}
	return max(0, today.DaysSince(anchor))
}

// longestClean walks the gaps between relapses, because a break habit's good
// days are the ones with no row. The relapse day itself is not clean, so two
// relapses eighteen days apart enclose a streak of 17.
func longestClean(relapses []Date, createdOn, today Date) int {
	if len(relapses) == 0 {
		return cleanStreak(nil, createdOn, today)
	}
	longest := max(0, relapses[0].DaysSince(createdOn))
	for i := 1; i < len(relapses); i++ {
		longest = max(longest, relapses[i].DaysSince(relapses[i-1])-1)
	}
	last := relapses[len(relapses)-1]
	return max(longest, cleanStreak(&last, createdOn, today))
}

// weeklyWindow is the number of days the weekly figures may honestly cover:
// seven once the habit is a week old, its lifetime before that. A habit
// created today cannot have missed the six days before it existed.
//
// A creation day later than the scored day means a past day is being scored;
// the lifetime says nothing useful there, so the full week is used.
func weeklyWindow(createdOn, today Date) int {
	lifetime := today.DaysSince(createdOn) + 1
	if lifetime < 1 {
		return WeekDays
	}
	return min(WeekDays, lifetime)
}

func countInWindow(set map[Date]struct{}, today Date, window int) int {
	n := 0
	for off := 0; off < window; off++ {
		if _, ok := set[today.AddDays(-off)]; ok {
			n++
		}
	}
	return n
}

// rate rounds to four decimals so the JSON carries 0.4286, not a float tail.
func rate(days, window int) float64 {
	if window == 0 {
		return 0
	}
	return math.Round(float64(days)/float64(window)*10000) / 10000
}

// DoneOn reports whether a habit counts as "good" on day d given the set of
// logged dates: logged for a build habit, not logged for a break habit.
// Used by insights, where every day in a range is classified.
func DoneOn(t HabitType, logged map[Date]struct{}, d Date) bool {
	_, ok := logged[d]
	if t == HabitBuild {
		return ok
	}
	return !ok
}
