// Package memory is an in-memory implementation of the service ports. It
// exists for tests: it honours the same ownership and uniqueness rules as the
// PostgreSQL repositories, so service and HTTP tests run without a database.
package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

type Store struct {
	mu     sync.Mutex
	nextID int64
	users  map[int64]domain.User
	habits map[int64]domain.Habit
	logs   map[int64]domain.HabitLog
	goals  map[int64]domain.Goal
	subs   map[string]domain.PushSubscription
	// delivered records claimed reminders, keyed by habit and local day.
	delivered map[deliveryKey]bool
}

type deliveryKey struct {
	habitID int64
	day     domain.Date
}

func New() *Store {
	return &Store{
		users:     map[int64]domain.User{},
		habits:    map[int64]domain.Habit{},
		logs:      map[int64]domain.HabitLog{},
		goals:     map[int64]domain.Goal{},
		subs:      map[string]domain.PushSubscription{},
		delivered: map[deliveryKey]bool{},
	}
}

func (s *Store) id() int64 { s.nextID++; return s.nextID }

// Users returns the store as a UserRepository, and so on for each port, so
// one Store can back every service in a test.
func (s *Store) Users() service.UserRepository         { return (*users)(s) }
func (s *Store) Habits() service.HabitRepository       { return (*habits)(s) }
func (s *Store) Logs() service.LogRepository           { return (*logs)(s) }
func (s *Store) Goals() service.GoalRepository         { return (*goals)(s) }
func (s *Store) Reminders() service.ReminderRepository { return (*reminders)(s) }

type users Store

func (r *users) Create(_ context.Context, email, hash string, name *string) (domain.User, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			return domain.User{}, domain.ErrDuplicate
		}
	}
	u := domain.User{ID: s.id(), Email: email, PasswordHash: hash, DisplayName: name, CreatedAt: time.Now(), Timezone: "UTC", Locale: "en"}
	s.users[u.ID] = u
	return u, nil
}

func (r *users) FindByEmail(_ context.Context, email string) (domain.User, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (r *users) FindByID(_ context.Context, id int64) (domain.User, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (r *users) UpdateDisplayName(_ context.Context, id int64, name *string) (domain.User, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	u.DisplayName = name
	s.users[id] = u
	return u, nil
}

func (r *users) UpdatePassword(_ context.Context, id int64, hash string) (domain.User, error) {
	return r.mutate(id, func(u *domain.User) { u.PasswordHash = hash; u.TokenVersion++ })
}

func (r *users) UpdateDevice(_ context.Context, id int64, timezone, locale string) (domain.User, error) {
	return r.mutate(id, func(u *domain.User) { u.Timezone, u.Locale = timezone, locale })
}

func (r *users) RevokeSessions(_ context.Context, id int64) (domain.User, error) {
	return r.mutate(id, func(u *domain.User) { u.TokenVersion++ })
}

func (r *users) mutate(id int64, f func(*domain.User)) (domain.User, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	f(&u)
	s.users[id] = u
	return u, nil
}

// Delete cascades like the foreign keys do.
func (r *users) Delete(_ context.Context, id int64) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.users, id)
	for hid, h := range s.habits {
		if h.UserID == id {
			s.deleteHabitLocked(hid)
		}
	}
	return nil
}

type habits Store

func (r *habits) List(_ context.Context, userID int64, includeArchived bool) ([]domain.Habit, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Habit
	for _, h := range s.habits {
		if h.UserID == userID && (includeArchived || h.ArchivedAt == nil) {
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *habits) Get(_ context.Context, userID, habitID int64) (domain.Habit, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.habits[habitID]
	if !ok || h.UserID != userID {
		return domain.Habit{}, domain.ErrNotFound
	}
	return h, nil
}

func (r *habits) Create(_ context.Context, h domain.Habit) (domain.Habit, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	h.ID, h.CreatedAt = s.id(), time.Now()
	h.Schedule = h.Schedule.Normalized()
	s.habits[h.ID] = h
	return h, nil
}

func (r *habits) Update(ctx context.Context, userID, habitID int64, p service.HabitPatch) (domain.Habit, error) {
	s := (*Store)(r)
	s.mu.Lock()
	h, ok := s.habits[habitID]
	if !ok || h.UserID != userID {
		s.mu.Unlock()
		return domain.Habit{}, domain.ErrNotFound
	}
	if p.Name.Set {
		h.Name = p.Name.Value
	}
	if p.Description.Set {
		h.Description = p.Description.Value
	}
	if p.Color.Set {
		h.Color = p.Color.Value
	}
	if p.ReminderTime.Set {
		h.ReminderTime = p.ReminderTime.Value
	}
	if p.Schedule.Set {
		h.Schedule = p.Schedule.Value.Normalized()
	}
	if p.Target.Set {
		h.Target = p.Target.Value
		// Same rule as postgres.rederiveStatuses.
		for id, l := range s.logs {
			if l.HabitID == h.ID && (l.Status == domain.LogCompleted || l.Status == domain.LogPartial) {
				if l.Amount == nil {
					l.Status = domain.LogCompleted
				} else {
					l.Status = h.LogStatusFor(l.Amount)
				}
				s.logs[id] = l
			}
		}
	}
	if p.Icon.Set {
		h.Icon = p.Icon.Value
	}
	if p.Archived.Set {
		if !p.Archived.Value {
			h.ArchivedAt = nil
		} else if h.ArchivedAt == nil {
			now := time.Now()
			h.ArchivedAt = &now
		}
	}
	s.habits[habitID] = h
	s.mu.Unlock()
	return h, nil
}

func (r *habits) Delete(_ context.Context, userID, habitID int64) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.habits[habitID]
	if !ok || h.UserID != userID {
		return domain.ErrNotFound
	}
	s.deleteHabitLocked(habitID)
	return nil
}

func (s *Store) deleteHabitLocked(habitID int64) {
	delete(s.habits, habitID)
	for id, l := range s.logs {
		if l.HabitID == habitID {
			delete(s.logs, id)
		}
	}
	for id, g := range s.goals {
		if g.HabitID == habitID {
			delete(s.goals, id)
		}
	}
}

type logs Store

func (r *logs) ListForHabits(_ context.Context, userID int64, ids []int64, rg service.LogRange) ([]domain.HabitLog, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[int64]bool{}
	for _, id := range ids {
		if h, ok := s.habits[id]; ok && h.UserID == userID {
			want[id] = true
		}
	}
	var out []domain.HabitLog
	for _, l := range s.logs {
		if !want[l.HabitID] || (rg.From != nil && l.Date < *rg.From) || (rg.To != nil && l.Date > *rg.To) {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HabitID != out[j].HabitID {
			return out[i].HabitID < out[j].HabitID
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

func (r *logs) Upsert(_ context.Context, userID int64, l domain.HabitLog) (domain.HabitLog, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.habits[l.HabitID]; !ok || h.UserID != userID {
		return domain.HabitLog{}, domain.ErrNotFound
	}
	for id, existing := range s.logs {
		if existing.HabitID == l.HabitID && existing.Date == l.Date {
			l.ID = id
			s.logs[id] = l
			return l, nil
		}
	}
	l.ID = s.id()
	s.logs[l.ID] = l
	return l, nil
}

func (r *logs) Delete(_ context.Context, userID, habitID int64, date domain.Date) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.habits[habitID]; !ok || h.UserID != userID {
		return nil
	}
	for id, l := range s.logs {
		if l.HabitID == habitID && l.Date == date {
			delete(s.logs, id)
		}
	}
	return nil
}

// Count reports how many log rows exist, for idempotency assertions.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.logs)
}

type goals Store

func (r *goals) withHabit(g domain.Goal) domain.Goal {
	h := r.habits[g.HabitID]
	g.HabitName, g.HabitType, g.HabitCreatedOn, g.HabitSchedule = h.Name, h.Type, h.CreatedOn, h.Schedule
	return g
}

func (r *goals) List(_ context.Context, userID int64) ([]domain.Goal, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Goal
	for _, g := range s.goals {
		if g.UserID == userID {
			out = append(out, r.withHabit(g))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (r *goals) Get(_ context.Context, userID, goalID int64) (domain.Goal, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.goals[goalID]
	if !ok || g.UserID != userID {
		return domain.Goal{}, domain.ErrNotFound
	}
	return r.withHabit(g), nil
}

func (r *goals) Create(_ context.Context, g domain.Goal) (int64, error) {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	g.ID, g.CreatedAt = s.id(), time.Now()
	s.goals[g.ID] = g
	return g.ID, nil
}

func (r *goals) Update(_ context.Context, userID, goalID int64, p service.GoalPatch) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.goals[goalID]
	if !ok || g.UserID != userID {
		return domain.ErrNotFound
	}
	if p.Title.Set {
		g.Title = p.Title.Value
	}
	if p.Description.Set {
		g.Description = p.Description.Value
	}
	if p.TargetDays.Set {
		g.TargetDays = p.TargetDays.Value
	}
	if p.TargetDate.Set {
		g.TargetDate = p.TargetDate.Value
	}
	if p.Status.Set {
		g.Status = p.Status.Value
	}
	s.goals[goalID] = g
	return nil
}

func (r *goals) Delete(_ context.Context, userID, goalID int64) error {
	s := (*Store)(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.goals[goalID]
	if !ok || g.UserID != userID {
		return domain.ErrNotFound
	}
	delete(s.goals, goalID)
	return nil
}
