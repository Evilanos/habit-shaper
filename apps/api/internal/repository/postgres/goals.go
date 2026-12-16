package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

type GoalRepo struct{ db *pgxpool.Pool }

func NewGoalRepo(db *pgxpool.Pool) *GoalRepo { return &GoalRepo{db: db} }

// The habit is joined on both id and owner, so a goal can never surface a
// habit belonging to someone else even if a row were somehow mislinked.
const goalSelect = `SELECT g.id, g.user_id, g.habit_id, g.title, g.description, g.target_days,
	g.target_date, g.status, g.created_at, g.created_on, h.name, h.type, h.created_on,
	h.schedule_kind, h.schedule_days, h.schedule_per_week
	FROM goals g JOIN habits h ON h.id = g.habit_id AND h.user_id = g.user_id`

func scanGoal(row rowScanner) (domain.Goal, error) {
	var (
		g          domain.Goal
		targetDate *time.Time
		goalOn     time.Time
		habitOn    time.Time
		sc         scheduleColumns
	)
	err := row.Scan(&g.ID, &g.UserID, &g.HabitID, &g.Title, &g.Description, &g.TargetDays,
		&targetDate, &g.Status, &g.CreatedAt, &goalOn, &g.HabitName, &g.HabitType, &habitOn,
		&sc.kind, &sc.days, &sc.perWeek)
	g.HabitSchedule = sc.schedule()
	g.TargetDate = toDatePtr(targetDate)
	g.CreatedOn = domain.DateOf(goalOn)
	g.HabitCreatedOn = domain.DateOf(habitOn)
	return g, translate(err)
}

// List returns every goal of the user. There is no status filter here:
// "achieved" is derived from log history, so the service filters after
// deriving it.
func (r *GoalRepo) List(ctx context.Context, userID int64) ([]domain.Goal, error) {
	rows, err := r.db.Query(ctx,
		goalSelect+` WHERE g.user_id = $1 ORDER BY g.created_at DESC, g.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Goal, error) { return scanGoal(row) })
}

func (r *GoalRepo) Get(ctx context.Context, userID, goalID int64) (domain.Goal, error) {
	return scanGoal(r.db.QueryRow(ctx, goalSelect+` WHERE g.id = $1 AND g.user_id = $2`, goalID, userID))
}

func (r *GoalRepo) Create(ctx context.Context, g domain.Goal) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx,
		`INSERT INTO goals (user_id, habit_id, title, description, target_days, target_date, status, created_on)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		g.UserID, g.HabitID, g.Title, g.Description, g.TargetDays, dateArg(g.TargetDate), g.Status,
		g.CreatedOn.Time()).Scan(&id)
	return id, translate(err)
}

func (r *GoalRepo) Update(ctx context.Context, userID, goalID int64, p service.GoalPatch) error {
	b := &updateBuilder{}
	if p.Title.Set {
		b.set("title", p.Title.Value)
	}
	if p.Description.Set {
		b.set("description", p.Description.Value)
	}
	if p.TargetDays.Set {
		b.set("target_days", p.TargetDays.Value)
	}
	if p.TargetDate.Set {
		b.set("target_date", dateArg(p.TargetDate.Value))
	}
	if p.Status.Set {
		b.set("status", p.Status.Value)
	}
	if b.empty() {
		return nil
	}
	b.raw("updated_at = now()")
	sql, args := b.build("goals", map[string]any{"id": goalID, "user_id": userID}, []string{"id", "user_id"})
	return execOne(ctx, r.db, sql, args...)
}

func (r *GoalRepo) Delete(ctx context.Context, userID, goalID int64) error {
	return execOne(ctx, r.db, `DELETE FROM goals WHERE id = $1 AND user_id = $2`, goalID, userID)
}
