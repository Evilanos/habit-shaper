package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/habitshaper/api/internal/domain"
)

type ReminderRepo struct{ db *pgxpool.Pool }

func NewReminderRepo(db *pgxpool.Pool) *ReminderRepo { return &ReminderRepo{db: db} }

func (r *ReminderRepo) SaveSubscription(ctx context.Context, s domain.PushSubscription) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth`,
		s.UserID, s.Endpoint, s.P256dh, s.Auth)
	return err
}

func (r *ReminderRepo) DeleteSubscription(ctx context.Context, userID int64, endpoint string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2`, userID, endpoint)
	return err
}

func (r *ReminderRepo) DeleteDeadSubscription(ctx context.Context, endpoint string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}

func (r *ReminderRepo) Subscriptions(ctx context.Context, userID int64) ([]domain.PushSubscription, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, user_id, endpoint, p256dh, auth FROM push_subscriptions WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.PushSubscription, error) {
		var s domain.PushSubscription
		err := row.Scan(&s.ID, &s.UserID, &s.Endpoint, &s.P256dh, &s.Auth)
		return s, err
	})
}

// claimDueSQL finds and claims due reminders in one statement.
//
// For each habit with a reminder it looks at the reminder's moment on the
// user's local "today" and "yesterday" — yesterday so that 23:58 is still
// caught by a tick at 00:03 — and keeps those within the grace window before
// `now`. Build habits already checked that day are skipped; break habits are
// always reminded, as encouragement. Schedules are honoured: no reminder on a
// weekday habit's day off, nor once a weekly target is met. Only users with a device subscribed are
// considered, so nothing is claimed that could never be delivered.
//
// The INSERT ... ON CONFLICT DO NOTHING RETURNING is the claim: two ticks
// racing over the same reminder both try to insert, only one row comes back.
const claimDueSQL = `
WITH candidates AS (
    SELECT h.id AS habit_id, h.user_id, h.name, h.type, u.locale,
           h.schedule_kind, h.schedule_days, h.schedule_per_week,
           (local.now_at::date - d.back) AS local_date,
           (local.now_at::date - d.back) + h.reminder_time AS remind_at,
           local.now_at
    FROM habits h
    JOIN users u ON u.id = h.user_id
    CROSS JOIN LATERAL (SELECT ($1::timestamptz AT TIME ZONE u.timezone) AS now_at) local
    CROSS JOIN (VALUES (0), (1)) AS d(back)
    WHERE h.reminder_time IS NOT NULL
      AND h.archived_at IS NULL
      AND EXISTS (SELECT 1 FROM push_subscriptions p WHERE p.user_id = h.user_id)
),
due AS (
    SELECT c.* FROM candidates c
    WHERE c.remind_at <= c.now_at
      AND c.remind_at > c.now_at - make_interval(secs => $2)
      AND NOT (c.type = 'build' AND EXISTS (
          SELECT 1 FROM habit_logs l WHERE l.habit_id = c.habit_id AND l.log_date = c.local_date AND l.status = 'completed'))
      -- A weekday habit's day off (bit 0 = Monday, isodow 1 = Monday).
      AND (c.schedule_kind <> 'weekdays'
           OR (c.schedule_days & (1 << (extract(isodow FROM c.local_date)::int - 1))) <> 0)
      -- A weekly habit whose target was already met earlier this week.
      AND (c.schedule_kind <> 'weekly' OR (
          SELECT count(*) FROM habit_logs l
          WHERE l.habit_id = c.habit_id
            AND l.log_date >= date_trunc('week', c.local_date)::date
            AND l.log_date < c.local_date AND l.status = 'completed') < c.schedule_per_week)
),
claimed AS (
    INSERT INTO reminder_deliveries (habit_id, local_date)
    SELECT habit_id, local_date FROM due
    ON CONFLICT DO NOTHING
    RETURNING habit_id, local_date
)
SELECT d.habit_id, d.user_id, d.name, d.type, d.locale, d.local_date
FROM due d JOIN claimed c ON c.habit_id = d.habit_id AND c.local_date = d.local_date`

func (r *ReminderRepo) ClaimDue(ctx context.Context, now time.Time, grace time.Duration) ([]domain.DueReminder, error) {
	rows, err := r.db.Query(ctx, claimDueSQL, now, grace.Seconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.DueReminder, error) {
		var (
			d    domain.DueReminder
			date time.Time
		)
		err := row.Scan(&d.HabitID, &d.UserID, &d.HabitName, &d.HabitType, &d.Locale, &date)
		d.LocalDate = domain.DateOf(date)
		return d, err
	})
}

// LoadOrCreateSetting returns the stored value for key, creating it with
// generate() the first time. Concurrent first boots agree on one value: the
// insert that loses the race is discarded and the winner's value is read.
func LoadOrCreateSetting(ctx context.Context, db *pgxpool.Pool, key string, generate func() (string, error)) (string, error) {
	var value string
	err := db.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, key).Scan(&value)
	if err == nil {
		return value, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	fresh, err := generate()
	if err != nil {
		return "", err
	}
	if _, err := db.Exec(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2) ON CONFLICT DO NOTHING`, key, fresh); err != nil {
		return "", err
	}
	err = db.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, key).Scan(&value)
	return value, err
}
