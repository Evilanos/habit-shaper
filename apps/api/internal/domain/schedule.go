package domain

// ScheduleKind says which days a build habit is expected on.
type ScheduleKind string

const (
	// ScheduleDaily: every day. The zero value of Schedule means daily, so
	// code that never heard of schedules keeps its meaning.
	ScheduleDaily ScheduleKind = "daily"
	// ScheduleWeekdays: only on the chosen days of the week (e.g. Mon–Fri).
	// Days off neither count nor break the streak.
	ScheduleWeekdays ScheduleKind = "weekdays"
	// ScheduleWeekly: any PerWeek days in each Monday–Sunday week. The streak
	// is counted in weeks.
	ScheduleWeekly ScheduleKind = "weekly"
)

// AllDays is the Days mask with every weekday set (bit 0 = Monday).
const AllDays uint8 = 0b1111111

type Schedule struct {
	Kind ScheduleKind
	// Days is a bitmask of weekdays for ScheduleWeekdays; bit 0 is Monday.
	Days uint8
	// PerWeek is the weekly target for ScheduleWeekly, 1..6 (7 is daily).
	PerWeek int
}

func (s Schedule) kind() ScheduleKind {
	if s.Kind == "" {
		return ScheduleDaily
	}
	return s.Kind
}

// Normalized returns the schedule with its zero value spelled out as daily.
func (s Schedule) Normalized() Schedule {
	switch s.kind() {
	case ScheduleWeekdays:
		return Schedule{Kind: ScheduleWeekdays, Days: s.Days & AllDays}
	case ScheduleWeekly:
		return Schedule{Kind: ScheduleWeekly, PerWeek: s.PerWeek}
	default:
		return Schedule{Kind: ScheduleDaily, Days: AllDays}
	}
}

// ScheduledOn reports whether d is one of the habit's days. Weekly habits
// have no fixed days: any day may be one of the week's PerWeek.
func (s Schedule) ScheduledOn(d Date) bool {
	if s.kind() != ScheduleWeekdays {
		return true
	}
	return s.Days&(1<<d.Weekday()) != 0
}

// StreakUnit is "weeks" for weekly habits and "days" otherwise.
func (s Schedule) StreakUnit() string {
	if s.kind() == ScheduleWeekly {
		return "weeks"
	}
	return "days"
}

// WeekStart returns the Monday of d's week.
func WeekStart(d Date) Date { return d.AddDays(-d.Weekday()) }
