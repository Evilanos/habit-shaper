package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

type HabitRepo struct{ db *pgxpool.Pool }

func NewHabitRepo(db *pgxpool.Pool) *HabitRepo { return &HabitRepo{db: db} }

// reminder_time is read back as "HH:MM" text, the same shape the API speaks.
const habitColumns = `id, user_id, name, type, description, color, icon, created_on, archived_at, created_at,
	to_char(reminder_time, 'HH24:MI'), schedule_kind, schedule_days, schedule_per_week,
	target_amount, target_unit`

// scheduleColumns are scanned into a schedule by scheduleFrom.
type scheduleColumns struct {
	kind    string
	days    int16
	perWeek *int16
}

func (c scheduleColumns) schedule() domain.Schedule {
	s := domain.Schedule{Kind: domain.ScheduleKind(c.kind), Days: uint8(c.days)}
	if c.perWeek != nil {
		s.PerWeek = int(*c.perWeek)
	}
	return s.Normalized()
}

// scheduleArgs returns the three column values for s.
func scheduleArgs(s domain.Schedule) (string, int16, *int16) {
	n := s.Normalized()
	var perWeek *int16
	if n.Kind == domain.ScheduleWeekly {
		v := int16(n.PerWeek)
		perWeek = &v
	}
	days := int16(domain.AllDays)
	if n.Kind == domain.ScheduleWeekdays {
		days = int16(n.Days)
	}
	return string(n.Kind), days, perWeek
}

func scanHabit(row rowScanner) (domain.Habit, error) {
	var (
		h            domain.Habit
		createdOn    time.Time
		sc           scheduleColumns
		targetAmount *int
		targetUnit   *string
	)
	err := row.Scan(&h.ID, &h.UserID, &h.Name, &h.Type, &h.Description, &h.Color, &h.Icon,
		&createdOn, &h.ArchivedAt, &h.CreatedAt, &h.ReminderTime, &sc.kind, &sc.days, &sc.perWeek,
		&targetAmount, &targetUnit)
	h.Schedule = sc.schedule()
	if targetAmount != nil && targetUnit != nil {
		h.Target = &domain.Quantity{Amount: *targetAmount, Unit: *targetUnit}
	}
	h.CreatedOn = domain.DateOf(createdOn)
	return h, translate(err)
}

func (r *HabitRepo) List(ctx context.Context, userID int64, includeArchived bool) ([]domain.Habit, error) {
	sql := `SELECT ` + habitColumns + ` FROM habits WHERE user_id = $1`
	if !includeArchived {
		sql += ` AND archived_at IS NULL`
	}
	sql += ` ORDER BY archived_at NULLS FIRST, created_at, id`

	rows, err := r.db.Query(ctx, sql, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Habit
	for rows.Next() {
		h, err := scanHabit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *HabitRepo) Get(ctx context.Context, userID, habitID int64) (domain.Habit, error) {
	return scanHabit(r.db.QueryRow(ctx,
		`SELECT `+habitColumns+` FROM habits WHERE id = $1 AND user_id = $2`, habitID, userID))
}

func (r *HabitRepo) Create(ctx context.Context, h domain.Habit) (domain.Habit, error) {
	kind, days, perWeek := scheduleArgs(h.Schedule)
	return scanHabit(r.db.QueryRow(ctx,
		`INSERT INTO habits (user_id, name, type, description, color, icon, created_on, reminder_time,
		                     schedule_kind, schedule_days, schedule_per_week, target_amount, target_unit)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8::time, $9, $10, $11, $12, $13) RETURNING `+habitColumns,
		h.UserID, h.Name, h.Type, h.Description, h.Color, h.Icon, h.CreatedOn.Time(), h.ReminderTime,
		kind, days, perWeek, amountArg(h.Target), unitArg(h.Target)))
}

func (r *HabitRepo) Update(ctx context.Context, userID, habitID int64, p service.HabitPatch) (domain.Habit, error) {
	b := &updateBuilder{}
	if p.Name.Set {
		b.set("name", p.Name.Value)
	}
	if p.Description.Set {
		b.set("description", p.Description.Value)
	}
	if p.Color.Set {
		b.set("color", p.Color.Value)
	}
	if p.Icon.Set {
		b.set("icon", p.Icon.Value)
	}
	if p.ReminderTime.Set {
		b.setCast("reminder_time", p.ReminderTime.Value, "time")
	}
	if p.Schedule.Set {
		kind, days, perWeek := scheduleArgs(p.Schedule.Value)
		b.setCast("schedule_kind", kind, "schedule_kind")
		b.set("schedule_days", days)
		b.set("schedule_per_week", perWeek)
	}
	if p.Target.Set {
		b.set("target_amount", amountArg(p.Target.Value))
		b.set("target_unit", unitArg(p.Target.Value))
	}
	if p.Archived.Set {
		if p.Archived.Value {
			// Keep the original archive time when archiving twice.
			b.raw("archived_at = COALESCE(archived_at, now())")
		} else {
			b.raw("archived_at = NULL")
		}
	}
	if b.empty() {
		return r.Get(ctx, userID, habitID)
	}
	b.raw("updated_at = now()")
	sql, args := b.build("habits", map[string]any{"id": habitID, "user_id": userID}, []string{"id", "user_id"})

	var out domain.Habit
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		h, err := scanHabit(tx.QueryRow(ctx, sql+` RETURNING `+habitColumns, args...))
		if err != nil {
			return err
		}
		out = h
		if p.Target.Set {
			return rederiveStatuses(ctx, tx, h)
		}
		return nil
	})
	return out, err
}

// rederiveStatuses re-scores every logged day after a target change, in the
// same transaction, so "25 pages" stops counting the moment the target
// becomes 30. A check-in logged before the habit was measurable has no
// amount and stays completed: it was a done day under the rules of its time.
func rederiveStatuses(ctx context.Context, tx pgx.Tx, h domain.Habit) error {
	_, err := tx.Exec(ctx,
		`UPDATE habit_logs SET status = CASE
		     WHEN $2::int IS NULL OR amount IS NULL OR amount >= $2 THEN 'completed'::log_status
		     ELSE 'partial'::log_status END
		 WHERE habit_id = $1 AND status IN ('completed', 'partial')`,
		h.ID, amountArg(h.Target))
	return err
}

func amountArg(q *domain.Quantity) *int {
	if q == nil {
		return nil
	}
	return &q.Amount
}

func unitArg(q *domain.Quantity) *string {
	if q == nil {
		return nil
	}
	return &q.Unit
}

func (r *HabitRepo) Delete(ctx context.Context, userID, habitID int64) error {
	return execOne(ctx, r.db, `DELETE FROM habits WHERE id = $1 AND user_id = $2`, habitID, userID)
}

// LogRepo stores habit_logs.
type LogRepo struct{ db *pgxpool.Pool }

func NewLogRepo(db *pgxpool.Pool) *LogRepo { return &LogRepo{db: db} }

const logColumns = `id, habit_id, log_date, status, note, amount`

func scanLog(row rowScanner) (domain.HabitLog, error) {
	var (
		l    domain.HabitLog
		date time.Time
	)
	err := row.Scan(&l.ID, &l.HabitID, &date, &l.Status, &l.Note, &l.Amount)
	l.Date = domain.DateOf(date)
	return l, translate(err)
}

func (r *LogRepo) ListForHabits(ctx context.Context, userID int64, habitIDs []int64, rg service.LogRange) ([]domain.HabitLog, error) {
	if len(habitIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+logColumns+` FROM habit_logs
		 WHERE user_id = $1 AND habit_id = ANY($2)
		   AND ($3::date IS NULL OR log_date >= $3)
		   AND ($4::date IS NULL OR log_date <= $4)
		 ORDER BY habit_id, log_date`,
		userID, habitIDs, dateArg(rg.From), dateArg(rg.To))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.HabitLog, error) { return scanLog(row) })
}

// Upsert relies on UNIQUE (habit_id, log_date): marking a marked day again
// only refreshes the note, it never creates a second row.
func (r *LogRepo) Upsert(ctx context.Context, userID int64, l domain.HabitLog) (domain.HabitLog, error) {
	return scanLog(r.db.QueryRow(ctx,
		`INSERT INTO habit_logs (habit_id, user_id, log_date, status, note, amount)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (habit_id, log_date) DO UPDATE SET status = EXCLUDED.status, note = EXCLUDED.note, amount = EXCLUDED.amount
		 RETURNING `+logColumns,
		l.HabitID, userID, l.Date.Time(), l.Status, l.Note, l.Amount))
}

func (r *LogRepo) Delete(ctx context.Context, userID, habitID int64, date domain.Date) error {
	_, err := r.db.Exec(ctx, `DELETE FROM habit_logs WHERE habit_id = $1 AND user_id = $2 AND log_date = $3`,
		habitID, userID, date.Time())
	return err
}
