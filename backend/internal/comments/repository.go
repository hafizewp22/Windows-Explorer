package comments

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) ListFolderComments(ctx context.Context, folderID int64, limit int) ([]Comment, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.body, to_char(c.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		       u.id, u.email, u.display_name
		FROM folder_comments c
		LEFT JOIN users u ON u.id = c.user_id
		WHERE c.folder_id = $1
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $2
	`, folderID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Comment, 0)
	for rows.Next() {
		var cm Comment
		var uid *int64
		var email *string
		var name *string
		if err := rows.Scan(&cm.ID, &cm.Body, &cm.CreatedAt, &uid, &email, &name); err != nil {
			return nil, err
		}
		if uid != nil {
			cm.User = &User{ID: *uid}
			if email != nil {
				cm.User.Email = *email
			}
			if name != nil {
				cm.User.DisplayName = *name
			}
		}
		out = append(out, cm)
	}
	return out, rows.Err()
}

func (r *Repository) AddFolderComment(ctx context.Context, folderID int64, userID int64, body string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO folder_comments (folder_id, user_id, body)
		VALUES ($1, $2, $3)
		RETURNING id
	`, folderID, userID, body).Scan(&id)
	return id, err
}

func (r *Repository) ListFileComments(ctx context.Context, fileID int64, limit int) ([]Comment, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.body, to_char(c.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		       u.id, u.email, u.display_name
		FROM file_comments c
		LEFT JOIN users u ON u.id = c.user_id
		WHERE c.file_id = $1
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $2
	`, fileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Comment, 0)
	for rows.Next() {
		var cm Comment
		var uid *int64
		var email *string
		var name *string
		if err := rows.Scan(&cm.ID, &cm.Body, &cm.CreatedAt, &uid, &email, &name); err != nil {
			return nil, err
		}
		if uid != nil {
			cm.User = &User{ID: *uid}
			if email != nil {
				cm.User.Email = *email
			}
			if name != nil {
				cm.User.DisplayName = *name
			}
		}
		out = append(out, cm)
	}
	return out, rows.Err()
}

func (r *Repository) AddFileComment(ctx context.Context, fileID int64, userID int64, body string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO file_comments (file_id, user_id, body)
		VALUES ($1, $2, $3)
		RETURNING id
	`, fileID, userID, body).Scan(&id)
	return id, err
}
