package memory

import (
	"context"
	"sort"
	"time"

	"github.com/habitshaper/api/internal/domain"
)

type reminders Store

func (r *reminders) SaveSubscription(_ context.Context, sub domain.PushSubscription) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.subs[sub.Endpoint]; ok {
		sub.ID = existing.ID
	} else {
		sub.ID = s.id()
	}
	s.subs[sub.Endpoint] = sub
	return nil
}

func (r *reminders) DeleteSubscription(_ context.Context, userID int64, endpoint string) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if sub, ok := s.subs[endpoint]; ok && sub.UserID == userID {
		delete(s.subs, endpoint)
	}
	return nil
}

func (r *reminders) DeleteDeadSubscription(_ context.Context, endpoint string) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, endpoint)
	return nil
}

func (r *reminders) Subscriptions(_ context.Context, userID int64) ([]domain.PushSubscription, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscriptionsLocked(userID), nil
}

func (s *Store) subscriptionsLocked(userID int64) []domain.PushSubscription {
	var out []domain.PushSubscription
	for _, sub := range s.subs {
		if sub.UserID == userID {
			out = append(out, sub)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ClaimDue mirrors the SQL in postgres/reminders.go: today's and yesterday's
// reminder moment in the user's zone, within the grace window, skipping build
// habits already done and users with no device, claimed once per local day.
func (r *reminders) ClaimDue(_ context.Context, now time.Time, grace time.Duration) ([]domain.DueReminder, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []domain.DueReminder
	for _, h := range s.habits {
		u := s.users[h.UserID]
		if h.ReminderTime == nil || h.ArchivedAt != nil || len(s.subscriptionsLocked(h.UserID)) == 0 {
			continue
		}
		loc, err := time.LoadLocation(u.Timezone)
		if err != nil {
			return nil, err
		}
		local := now.In(loc)
		at, _ := time.Parse("15:04", *h.ReminderTime)
		for back := 0; back <= 1; back++ {
			day := local.AddDate(0, 0, -back)
			remindAt := time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, loc)
			if remindAt.After(local) || !remindAt.After(local.Add(-grace)) {
				continue
			}
			key := deliveryKey{habitID: h.ID, day: domain.DateOf(day)}
			if s.delivered[key] || (h.Type == domain.HabitBuild && s.loggedLocked(h.ID, key.day)) {
				continue
			}
			if !h.Schedule.ScheduledOn(key.day) {
				continue
			}
			if h.Schedule.Kind == domain.ScheduleWeekly && s.loggedBetweenLocked(h.ID, domain.WeekStart(key.day), key.day) >= h.Schedule.PerWeek {
				continue
			}
			s.delivered[key] = true
			out = append(out, domain.DueReminder{
				HabitID: h.ID, UserID: h.UserID, HabitName: h.Name, HabitType: h.Type,
				Locale: u.Locale, LocalDate: key.day,
			})
		}
	}
	return out, nil
}

// loggedBetweenLocked counts log days in [from, before).
func (s *Store) loggedBetweenLocked(habitID int64, from, before domain.Date) int {
	n := 0
	for _, l := range s.logs {
		if l.HabitID == habitID && l.Date >= from && l.Date < before && l.Status == domain.LogCompleted {
			n++
		}
	}
	return n
}

func (s *Store) loggedLocked(habitID int64, day domain.Date) bool {
	for _, l := range s.logs {
		if l.HabitID == habitID && l.Date == day && l.Status == domain.LogCompleted {
			return true
		}
	}
	return false
}
