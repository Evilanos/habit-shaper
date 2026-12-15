package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar day with no time and no timezone, stored as the number of
// days since 1970-01-01.
//
// Habit completion is a day-level concept. Representing it as an instant would
// let a server clock or a daylight-saving hour decide which day a user's check
// belongs to; representing it as a plain day number makes "consecutive days"
// simple integer arithmetic, and makes the type comparable and usable as a map
// key.
type Date int32

const isoLayout = "2006-01-02"

// ParseDate parses a strict YYYY-MM-DD string. Impossible dates such as
// 2026-02-30 are rejected rather than rolled forward into March.
func ParseDate(s string) (Date, error) {
	if len(s) != len(isoLayout) {
		return 0, fmt.Errorf("expected a date in YYYY-MM-DD form, got %q", s)
	}
	t, err := time.Parse(isoLayout, s)
	if err != nil {
		return 0, fmt.Errorf("%q is not a real calendar date", s)
	}
	return DateOf(t), nil
}

// MustParseDate is ParseDate for literals in tests and seed data.
func MustParseDate(s string) Date {
	d, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

// DateOf returns the calendar day of t, read in t's own location.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	utc := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return Date(utc.Unix() / 86400)
}

// Time returns midnight UTC of the day, for drivers that need a time.Time.
func (d Date) Time() time.Time { return time.Unix(int64(d)*86400, 0).UTC() }

func (d Date) String() string { return d.Time().Format(isoLayout) }

// AddDays shifts the date by n days; n may be negative.
func (d Date) AddDays(n int) Date { return d + Date(n) }

// DaysSince returns the whole days from other to d; negative when d is earlier.
func (d Date) DaysSince(other Date) int { return int(d - other) }

// Weekday returns the day of the week, Monday = 0 … Sunday = 6.
func (d Date) Weekday() int { return (int(d.Time().Weekday()) + 6) % 7 }

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
