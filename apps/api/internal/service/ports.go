// Package service holds the application's use cases. It depends only on the
// domain package and on the interfaces declared in this file; the concrete
// database and crypto implementations are injected from cmd/api.
package service

import (
	"context"
	"time"

	"github.com/habitshaper/api/internal/domain"
)

// Every repository method that takes a userID filters by it in SQL. The auth
// middleware proves who is calling; the WHERE clause proves what they may read.

type UserRepository interface {
	Create(ctx context.Context, email, passwordHash string, displayName *string) (domain.User, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	FindByID(ctx context.Context, id int64) (domain.User, error)
	UpdateDisplayName(ctx context.Context, id int64, displayName *string) (domain.User, error)
	// UpdatePassword also bumps token_version, revoking every existing session.
	UpdatePassword(ctx context.Context, id int64, passwordHash string) (domain.User, error)
	// RevokeSessions bumps token_version without touching the password.
	RevokeSessions(ctx context.Context, id int64) (domain.User, error)
	Delete(ctx context.Context, id int64) error
}

type HabitPatch struct {
	Name        domain.Optional[string]
	Description domain.Optional[*string]
	Color       domain.Optional[*string]
	Icon        domain.Optional[*string]
	Archived    domain.Optional[bool]
}

type HabitRepository interface {
	List(ctx context.Context, userID int64, includeArchived bool) ([]domain.Habit, error)
	Get(ctx context.Context, userID, habitID int64) (domain.Habit, error)
	Create(ctx context.Context, h domain.Habit) (domain.Habit, error)
	Update(ctx context.Context, userID, habitID int64, patch HabitPatch) (domain.Habit, error)
	Delete(ctx context.Context, userID, habitID int64) error
}

// LogRange bounds a log query; a nil end is open.
type LogRange struct {
	From *domain.Date
	To   *domain.Date
}

type LogRepository interface {
	ListForHabits(ctx context.Context, userID int64, habitIDs []int64, r LogRange) ([]domain.HabitLog, error)
	// Upsert is idempotent on (habit, date): a double tap cannot create a
	// second row for the same day.
	Upsert(ctx context.Context, userID int64, log domain.HabitLog) (domain.HabitLog, error)
	Delete(ctx context.Context, userID, habitID int64, date domain.Date) error
}

type GoalPatch struct {
	Title       domain.Optional[string]
	Description domain.Optional[*string]
	TargetDays  domain.Optional[*int]
	TargetDate  domain.Optional[*domain.Date]
	Status      domain.Optional[domain.GoalStatus]
}

type GoalRepository interface {
	List(ctx context.Context, userID int64, status *domain.GoalStatus) ([]domain.Goal, error)
	Get(ctx context.Context, userID, goalID int64) (domain.Goal, error)
	Create(ctx context.Context, g domain.Goal) (int64, error)
	Update(ctx context.Context, userID, goalID int64, patch GoalPatch) error
	Delete(ctx context.Context, userID, goalID int64) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

type TokenIssuer interface {
	Issue(userID int64, version int) (token string, expiresAt time.Time, err error)
}

// Clock returns the server's current instant. Injected so date-bound rules
// are testable without waiting for midnight.
type Clock func() time.Time
