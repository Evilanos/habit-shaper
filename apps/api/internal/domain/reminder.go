package domain

import "regexp"

// PushSubscription is one device that agreed to receive Web Push messages.
// The fields mirror the browser's PushSubscription.toJSON().
type PushSubscription struct {
	ID       int64
	UserID   int64
	Endpoint string
	P256dh   string
	Auth     string
}

// DueReminder is a reminder the scheduler has claimed and must now deliver.
type DueReminder struct {
	HabitID   int64
	UserID    int64
	HabitName string
	HabitType HabitType
	Locale    string
	LocalDate Date
}

var clockTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// ValidClockTime reports whether s is a 24-hour "HH:MM" time.
func ValidClockTime(s string) bool { return clockTime.MatchString(s) }
