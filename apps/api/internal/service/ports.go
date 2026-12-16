// Package service holds the application's use cases. It depends only on the
// domain package and on the interfaces declared in this file; the concrete
// database and crypto implementations are injected from cmd/api.
package service

import (
	"context"
	"errors"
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
	// UpdateDevice records the timezone and language the user's device reports.
	UpdateDevice(ctx context.Context, id int64, timezone, locale string) (domain.User, error)
	// UpdatePassword also bumps token_version, revoking every existing session.
	UpdatePassword(ctx context.Context, id int64, passwordHash string) (domain.User, error)
	// RevokeSessions bumps token_version without touching the password.
	RevokeSessions(ctx context.Context, id int64) (domain.User, error)
	Delete(ctx context.Context, id int64) error
}

type HabitPatch struct {
	Name         domain.Optional[string]
	Description  domain.Optional[*string]
	Color        domain.Optional[*string]
	Icon         domain.Optional[*string]
	Archived     domain.Optional[bool]
	ReminderTime domain.Optional[*string]
	Schedule     domain.Optional[domain.Schedule]
	// Target changes re-derive the status of every amount already logged.
	Target domain.Optional[*domain.Quantity]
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
	List(ctx context.Context, userID int64) ([]domain.Goal, error)
	Get(ctx context.Context, userID, goalID int64) (domain.Goal, error)
	Create(ctx context.Context, g domain.Goal) (int64, error)
	Update(ctx context.Context, userID, goalID int64, patch GoalPatch) error
	Delete(ctx context.Context, userID, goalID int64) error
}

type ReminderRepository interface {
	// SaveSubscription upserts by endpoint: a device that subscribes again,
	// or under another account, ends up with exactly one row.
	SaveSubscription(ctx context.Context, sub domain.PushSubscription) error
	DeleteSubscription(ctx context.Context, userID int64, endpoint string) error
	// DeleteDeadSubscription removes a subscription the push service reported gone.
	DeleteDeadSubscription(ctx context.Context, endpoint string) error
	Subscriptions(ctx context.Context, userID int64) ([]domain.PushSubscription, error)
	// ClaimDue atomically finds reminders due at `now` (within `grace`, for
	// ticks missed during a restart) and records them as delivered for the
	// user's local day. Only the claimed ones are returned, so concurrent
	// callers never get the same reminder.
	ClaimDue(ctx context.Context, now time.Time, grace time.Duration) ([]domain.DueReminder, error)
}

// PushSender delivers one encrypted Web Push message to one device.
type PushSender interface {
	Send(ctx context.Context, sub domain.PushSubscription, payload []byte) error
}

// ErrSubscriptionGone is returned by a PushSender when the push service says
// the subscription no longer exists (HTTP 404/410). The caller deletes it.
var ErrSubscriptionGone = errors.New("push subscription gone")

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
