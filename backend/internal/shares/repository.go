package shares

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

func (r *Repository) UpsertFolderShare(ctx context.Context, folderID int64, userID int64, permission string, createdBy int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO folder_shares (folder_id, user_id, permission, created_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (folder_id, user_id)
		DO UPDATE SET permission = EXCLUDED.permission, created_by = EXCLUDED.created_by, created_at = now()
	`, folderID, userID, permission, createdBy)
	return err
}

func (r *Repository) DeleteFolderShare(ctx context.Context, folderID int64, userID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM folder_shares WHERE folder_id = $1 AND user_id = $2`, folderID, userID)
	return err
}

func (r *Repository) ListFolderShares(ctx context.Context, folderID int64) ([]Share, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.user_id, s.permission, u.id, u.email, u.display_name
		FROM folder_shares s
		JOIN users u ON u.id = s.user_id
		WHERE s.folder_id = $1
		ORDER BY u.display_name ASC, u.email ASC
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Share, 0)
	for rows.Next() {
		var sh Share
		var u User
		if err := rows.Scan(&sh.UserID, &sh.Permission, &u.ID, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		sh.User = &u
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (r *Repository) UpsertFileShare(ctx context.Context, fileID int64, userID int64, permission string, createdBy int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO file_shares (file_id, user_id, permission, created_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (file_id, user_id)
		DO UPDATE SET permission = EXCLUDED.permission, created_by = EXCLUDED.created_by, created_at = now()
	`, fileID, userID, permission, createdBy)
	return err
}

func (r *Repository) DeleteFileShare(ctx context.Context, fileID int64, userID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM file_shares WHERE file_id = $1 AND user_id = $2`, fileID, userID)
	return err
}

func (r *Repository) ListFileShares(ctx context.Context, fileID int64) ([]Share, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.user_id, s.permission, u.id, u.email, u.display_name
		FROM file_shares s
		JOIN users u ON u.id = s.user_id
		WHERE s.file_id = $1
		ORDER BY u.display_name ASC, u.email ASC
	`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Share, 0)
	for rows.Next() {
		var sh Share
		var u User
		if err := rows.Scan(&sh.UserID, &sh.Permission, &u.ID, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		sh.User = &u
		out = append(out, sh)
	}
	return out, rows.Err()
}
