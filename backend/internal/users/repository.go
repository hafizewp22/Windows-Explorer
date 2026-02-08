package users

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type userWithHash struct {
	User
	PasswordHash *string
}

func (r *Repository) Create(ctx context.Context, email string, displayName string, passwordHash string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (email, display_name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, email, display_name, code_color_mode
	`, email, displayName, passwordHash).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CodeColorMode)
	return u, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (userWithHash, error) {
	var u userWithHash
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, display_name, code_color_mode, password_hash
		FROM users
		WHERE lower(email) = lower($1)
	`, email).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CodeColorMode, &u.PasswordHash)
	return u, err
}

func (r *Repository) GetByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, display_name, code_color_mode
		FROM users
		WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CodeColorMode)
	return u, err
}

func (r *Repository) List(ctx context.Context, query string, limit int) ([]User, error) {
	q := strings.TrimSpace(query)
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, email, display_name, code_color_mode
		FROM users
		WHERE ($1 = '')
		   OR (email ILIKE '%' || $1 || '%')
		   OR (display_name ILIKE '%' || $1 || '%')
		ORDER BY display_name ASC, email ASC
		LIMIT $2
	`, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]User, 0)
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.CodeColorMode); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *Repository) UpdateCodeColorMode(ctx context.Context, userID int64, mode string) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET code_color_mode = $1 WHERE id = $2`, mode, userID)
	return err
}
