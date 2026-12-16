package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/habitshaper/api/internal/domain"
)

type UserRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) *UserRepo { return &UserRepo{db: db} }

const userColumns = `id, email, password_hash, display_name, created_at, token_version, timezone, locale`

type rowScanner interface{ Scan(dest ...any) error }

func scanUser(row rowScanner) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.TokenVersion, &u.Timezone, &u.Locale)
	return u, translate(err)
}

func (r *UserRepo) Create(ctx context.Context, email, hash string, displayName *string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, $2, $3) RETURNING `+userColumns,
		email, hash, displayName))
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

func (r *UserRepo) FindByID(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepo) UpdateDisplayName(ctx context.Context, id int64, name *string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET display_name = $2 WHERE id = $1 RETURNING `+userColumns, id, name))
}

func (r *UserRepo) UpdateDevice(ctx context.Context, id int64, timezone, locale string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET timezone = $2, locale = $3 WHERE id = $1 RETURNING `+userColumns, id, timezone, locale))
}

func (r *UserRepo) UpdatePassword(ctx context.Context, id int64, hash string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET password_hash = $2, token_version = token_version + 1 WHERE id = $1 RETURNING `+userColumns,
		id, hash))
}

func (r *UserRepo) RevokeSessions(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET token_version = token_version + 1 WHERE id = $1 RETURNING `+userColumns, id))
}

func (r *UserRepo) Delete(ctx context.Context, id int64) error {
	return execOne(ctx, r.db, `DELETE FROM users WHERE id = $1`, id)
}

// execOne runs a statement that must touch exactly one row; zero rows means
// the target does not exist for this caller.
func execOne(ctx context.Context, db *pgxpool.Pool, sql string, args ...any) error {
	tag, err := db.Exec(ctx, sql, args...)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
