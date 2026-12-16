package service

import (
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/habitshaper/api/internal/domain"
)

// fieldErrors collects per-field problems and turns them into one validation
// error, so a form shows every mistake at once rather than one per submit.
type fieldErrors map[string]string

func (f fieldErrors) add(field, msg string) {
	if _, exists := f[field]; !exists {
		f[field] = msg
	}
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return domain.NewValidation(f)
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const (
	maxEmail        = 255
	minPassword     = 8
	maxPassword     = 72 // bcrypt ignores everything past 72 bytes
	maxDisplayName  = 100
	maxHabitName    = 120
	maxDescription  = 500
	maxIcon         = 16
	maxNote         = 300
	maxGoalTitle    = 160
	maxTargetDays   = 3650
	maxBackfillDays = 365
	maxTargetAmount = 100000
	maxLogAmount    = 1000000
	maxUnit         = 16
)

func normalizeEmail(raw string, errs fieldErrors) string {
	email := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case email == "":
		errs.add("email", "Email is required")
	case len(email) > maxEmail:
		errs.add("email", "Email is too long")
	default:
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
			errs.add("email", "Enter a valid email address")
		}
	}
	return email
}

func checkPassword(field, pw string, errs fieldErrors) {
	switch {
	case utf8.RuneCountInString(pw) < minPassword:
		errs.add(field, "Use at least 8 characters")
	case len(pw) > maxPassword:
		errs.add(field, "Use at most 72 bytes")
	}
}

// requiredText trims s and checks it is non-empty and within max runes.
func requiredText(field, s string, max int, errs fieldErrors) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		errs.add(field, "This field is required")
	case utf8.RuneCountInString(s) > max:
		errs.add(field, "Keep this under "+strconv.Itoa(max)+" characters")
	}
	return s
}

// optionalText trims s and turns blank into nil, so "" and null mean the same.
func optionalText(field string, s *string, max int, errs fieldErrors) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	if utf8.RuneCountInString(v) > max {
		errs.add(field, "Keep this under "+strconv.Itoa(max)+" characters")
	}
	return &v
}

// checkSchedule turns the client's schedule into the stored one. Nil means
// daily. Break habits are daily by nature; anything else is refused.
func checkSchedule(t domain.HabitType, in *ScheduleInput, errs fieldErrors) domain.Schedule {
	if in == nil || in.Kind == "" || in.Kind == string(domain.ScheduleDaily) {
		return domain.Schedule{Kind: domain.ScheduleDaily}.Normalized()
	}
	if t == domain.HabitBreak {
		errs.add("schedule", "Habits to break are tracked every day")
		return domain.Schedule{}
	}
	switch domain.ScheduleKind(in.Kind) {
	case domain.ScheduleWeekdays:
		var mask uint8
		for _, d := range in.Days {
			if d < 0 || d > 6 {
				errs.add("schedule", "Pick days of the week")
				return domain.Schedule{}
			}
			mask |= 1 << d
		}
		if mask == 0 {
			errs.add("schedule", "Pick at least one day")
			return domain.Schedule{}
		}
		// All seven days is simply daily; store it as such.
		if mask == domain.AllDays {
			return domain.Schedule{Kind: domain.ScheduleDaily}.Normalized()
		}
		return domain.Schedule{Kind: domain.ScheduleWeekdays, Days: mask}
	case domain.ScheduleWeekly:
		if in.PerWeek < 1 || in.PerWeek > 6 {
			errs.add("schedule", "Choose 1 to 6 days a week")
			return domain.Schedule{}
		}
		return domain.Schedule{Kind: domain.ScheduleWeekly, PerWeek: in.PerWeek}
	}
	errs.add("schedule", "Unknown schedule")
	return domain.Schedule{}
}

// checkTarget validates a measurable habit's daily target. Amounts are whole
// numbers, so a target is written in the unit that makes it one (2000 ml,
// not 2 L). Break habits have nothing to measure.
func checkTarget(t domain.HabitType, in *TargetInput, errs fieldErrors) *domain.Quantity {
	if in == nil {
		return nil
	}
	if t == domain.HabitBreak {
		errs.add("target", "Habits to break have nothing to measure")
		return nil
	}
	unit := strings.TrimSpace(in.Unit)
	switch {
	case in.Amount < 1 || in.Amount > maxTargetAmount:
		errs.add("target", "Use a whole number between 1 and 100000")
	case unit == "" || utf8.RuneCountInString(unit) > maxUnit:
		errs.add("target", "Give a short unit, such as ml or pages")
	default:
		return &domain.Quantity{Amount: in.Amount, Unit: unit}
	}
	return nil
}

// optionalClockTime accepts "HH:MM" (24-hour) or blank/nil for "no reminder".
func optionalClockTime(s *string, errs fieldErrors) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	v := strings.TrimSpace(*s)
	if !domain.ValidClockTime(v) {
		errs.add("reminderTime", "Use a time such as 07:30")
		return nil
	}
	return &v
}

func optionalColor(s *string, errs fieldErrors) *string {
	if s == nil || *s == "" {
		return nil
	}
	if !hexColor.MatchString(*s) {
		errs.add("color", "Use a hex color such as #2f7d5d")
		return nil
	}
	v := strings.ToLower(*s)
	return &v
}
