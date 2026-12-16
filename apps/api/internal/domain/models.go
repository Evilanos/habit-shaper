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

// StatusFor returns the only status a habit of type t may record. The client
// never chooses it: a build habit records completed days, a break habit
// records relapses.
func StatusFor(t HabitType) LogStatus {
	if t == HabitBuild {
		return LogCompleted
	}
	return LogRelapsed
}

type GoalStatus string

const (
	GoalActive    GoalStatus = "active"
	GoalAchieved  GoalStatus = "achieved"
	GoalAbandoned GoalStatus = "abandoned"
)

func (s GoalStatus) Valid() bool {
	return s == GoalActive || s == GoalAchieved || s == GoalAbandoned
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
}

type HabitLog struct {
	ID      int64
	HabitID int64
	Date    Date
	Status  LogStatus
	Note    *string
}

type Goal struct {
	ID          int64
	UserID      int64
	HabitID     int64
	Title       string
	Description *string
	TargetDays  *int
	TargetDate  *Date
	Status      GoalStatus
	CreatedAt   time.Time
	// Joined from the linked habit; a goal has no build/break nature of its own.
	HabitName      string
	HabitType      HabitType
	HabitCreatedOn Date
}
