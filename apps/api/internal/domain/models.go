package domain

import "time"

type HabitType string

const (
	HabitBuild HabitType = "build"
	HabitBreak HabitType = "break"
)

func (t HabitType) Valid() bool { return t == HabitBuild || t == HabitBreak }

type LogStatus string

const (
	LogCompleted LogStatus = "completed"
	LogRelapsed  LogStatus = "relapsed"
)

// LogPartial is a measurable habit's day below target: progress that is
// kept and shown, but is not a completed day for any streak or count.
const LogPartial LogStatus = "partial"

// StatusFor returns the status a full day of a habit of type t records. The
// client never chooses it: a build habit records completed days, a break
// habit records relapses.
func StatusFor(t HabitType) LogStatus {
	if t == HabitBuild {
		return LogCompleted
	}
	return LogRelapsed
}

// Quantity is a measurable habit's daily target, e.g. 2000 "ml".
type Quantity struct {
	Amount int
	Unit   string
}

// LogStatusFor decides a day's status from what was logged: for a measurable
// habit, completed once the amount reaches the target and partial before.
func (h Habit) LogStatusFor(amount *int) LogStatus {
	if h.Type == HabitBuild && h.Target != nil && (amount == nil || *amount < h.Target.Amount) {
		return LogPartial
	}
	return StatusFor(h.Type)
}

type GoalStatus string

const (
	GoalActive    GoalStatus = "active"
	GoalAchieved  GoalStatus = "achieved"
	GoalAbandoned GoalStatus = "abandoned"
)

// Valid reports whether s is a status a goal can be shown with, e.g. in a filter.
func (s GoalStatus) Valid() bool {
	return s == GoalActive || s == GoalAchieved || s == GoalAbandoned
}

// Settable reports whether a user may set s directly. Achieved is reached,
// not declared.
func (s GoalStatus) Settable() bool {
	return s == GoalActive || s == GoalAbandoned
}

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	DisplayName  *string
	CreatedAt    time.Time
	// TokenVersion is embedded in every session token. A token whose version
	// no longer matches has been revoked.
	TokenVersion int
	// Timezone (IANA, e.g. "Asia/Jakarta") and Locale ("id", "en") are
	// reported by the user's device. The server needs them to send a
	// reminder at the user's 07:00, worded in their language.
	Timezone string
	Locale   string
}

type Habit struct {
	ID          int64
	UserID      int64
	Name        string
	Type        HabitType
	Description *string
	Color       *string
	Icon        *string
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	// CreatedOn is the calendar day the habit was created in the user's own
	// timezone. It anchors a break habit's clean streak and clamps the weekly
	// window, so it is stored as the client's day rather than derived from a
	// UTC timestamp that may land on a different day.
	CreatedOn Date
	// ReminderTime is the local wall-clock time of the daily reminder, as
	// "HH:MM", or nil for none.
	ReminderTime *string
	// Schedule says which days the habit is expected on (build habits only).
	Schedule Schedule
	// Target makes a build habit measurable; nil for a plain check-in.
	Target *Quantity
}

// StreakInput is the habit's scoring input for `today` with the given logs.
func (h Habit) StreakInput(today Date, logs []HabitLog) StreakInput {
	return StreakInput{Type: h.Type, Today: today, CreatedOn: h.CreatedOn, Logs: logs, Schedule: h.Schedule}
}

type HabitLog struct {
	ID      int64
	HabitID int64
	Date    Date
	Status  LogStatus
	Note    *string
	// Amount is the day's total for a measurable habit, nil otherwise.
	Amount *int
}

type Goal struct {
	ID          int64
	UserID      int64
	HabitID     int64
	Title       string
	Description *string
	TargetDays  *int
	TargetDate  *Date
	// Status is the user's intent: active or abandoned. Achieved is never
	// stored; it is derived from the habit's history (see GoalProgress).
	Status    GoalStatus
	CreatedAt time.Time
	// CreatedOn is the user's local day the goal was set. Only streaks reached
	// on or after it count toward achievement.
	CreatedOn Date
	// Joined from the linked habit; a goal has no build/break nature of its own.
	HabitName      string
	HabitType      HabitType
	HabitCreatedOn Date
	HabitSchedule  Schedule
}
