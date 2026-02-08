package acl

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

func (r *Repository) CanViewFolder(ctx context.Context, folderID int64, userID int64) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id, f.parent_id
			FROM folders f
			JOIN ancestors a ON f.id = a.parent_id
		)
		SELECT
			EXISTS(SELECT 1 FROM folders f WHERE f.id = $1 AND f.created_by = $2)
			OR EXISTS(
				SELECT 1
				FROM folder_shares s
				JOIN ancestors a ON a.id = s.folder_id
				WHERE s.user_id = $2
			)
	`, folderID, userID).Scan(&ok)
	return ok, err
}

func (r *Repository) CanEditFolder(ctx context.Context, folderID int64, userID int64) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id, f.parent_id
			FROM folders f
			JOIN ancestors a ON f.id = a.parent_id
		)
		SELECT
			EXISTS(SELECT 1 FROM folders f WHERE f.id = $1 AND f.created_by = $2)
			OR EXISTS(
				SELECT 1
				FROM folder_shares s
				JOIN ancestors a ON a.id = s.folder_id
				WHERE s.user_id = $2 AND s.permission = 'edit'
			)
	`, folderID, userID).Scan(&ok)
	return ok, err
}

func (r *Repository) CanViewFile(ctx context.Context, fileID int64, userID int64) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		WITH RECURSIVE file_row AS (
			SELECT id, folder_id, created_by
			FROM files
			WHERE id = $1
		),
		ancestors AS (
			SELECT f.id AS folder_id, f.parent_id
			FROM folders f
			JOIN file_row fr ON f.id = fr.folder_id
			UNION ALL
			SELECT f2.id AS folder_id, f2.parent_id
			FROM folders f2
			JOIN ancestors a ON f2.id = a.parent_id
		)
		SELECT
			EXISTS(SELECT 1 FROM file_row fr WHERE fr.created_by = $2)
			OR EXISTS(SELECT 1 FROM file_shares s WHERE s.file_id = $1 AND s.user_id = $2)
			OR EXISTS(
				SELECT 1
				FROM folder_shares fs
				JOIN ancestors a ON a.folder_id = fs.folder_id
				WHERE fs.user_id = $2
			)
	`, fileID, userID).Scan(&ok)
	return ok, err
}

func (r *Repository) CanEditFile(ctx context.Context, fileID int64, userID int64) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		WITH RECURSIVE file_row AS (
			SELECT id, folder_id, created_by
			FROM files
			WHERE id = $1
		),
		ancestors AS (
			SELECT f.id AS folder_id, f.parent_id
			FROM folders f
			JOIN file_row fr ON f.id = fr.folder_id
			UNION ALL
			SELECT f2.id AS folder_id, f2.parent_id
			FROM folders f2
			JOIN ancestors a ON f2.id = a.parent_id
		)
		SELECT
			EXISTS(SELECT 1 FROM file_row fr WHERE fr.created_by = $2)
			OR EXISTS(SELECT 1 FROM file_shares s WHERE s.file_id = $1 AND s.user_id = $2 AND s.permission = 'edit')
			OR EXISTS(
				SELECT 1
				FROM folder_shares fs
				JOIN ancestors a ON a.folder_id = fs.folder_id
				WHERE fs.user_id = $2 AND fs.permission = 'edit'
			)
	`, fileID, userID).Scan(&ok)
	return ok, err
}
