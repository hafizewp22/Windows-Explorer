package publiclinks

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/folders"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) GetActiveFileToken(ctx context.Context, fileID int64) (string, error) {
	var token string
	err := r.pool.QueryRow(ctx, `
		SELECT token
		FROM file_public_links
		WHERE file_id = $1 AND revoked_at IS NULL
		LIMIT 1
	`, fileID).Scan(&token)
	return token, err
}

func (r *Repository) InsertFileToken(ctx context.Context, token string, fileID int64, permission string, createdBy int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO file_public_links (token, file_id, permission, created_by)
		VALUES ($1, $2, $3, $4)
	`, token, fileID, permission, createdBy)
	return err
}

func (r *Repository) RevokeFileToken(ctx context.Context, fileID int64) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE file_public_links
		SET revoked_at = now()
		WHERE file_id = $1 AND revoked_at IS NULL
	`, fileID)
	return err
}

func (r *Repository) GetActiveFolderToken(ctx context.Context, folderID int64) (string, error) {
	var token string
	err := r.pool.QueryRow(ctx, `
		SELECT token
		FROM folder_public_links
		WHERE folder_id = $1 AND revoked_at IS NULL
		LIMIT 1
	`, folderID).Scan(&token)
	return token, err
}

func (r *Repository) InsertFolderToken(ctx context.Context, token string, folderID int64, permission string, createdBy int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO folder_public_links (token, folder_id, permission, created_by)
		VALUES ($1, $2, $3, $4)
	`, token, folderID, permission, createdBy)
	return err
}

func (r *Repository) RevokeFolderToken(ctx context.Context, folderID int64) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE folder_public_links
		SET revoked_at = now()
		WHERE folder_id = $1 AND revoked_at IS NULL
	`, folderID)
	return err
}

func (r *Repository) GetFileContentByToken(ctx context.Context, token string) (files.FileMeta, []byte, error) {
	var m files.FileMeta
	var content []byte
	err := r.pool.QueryRow(ctx, `
		SELECT f.id, f.folder_id, f.name, f.size_bytes, f.mime_type,
		       to_char(f.updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at,
		       f.content
		FROM file_public_links p
		JOIN files f ON f.id = p.file_id
		WHERE p.token = $1
		  AND p.revoked_at IS NULL
		  AND f.deleted_at IS NULL
	`, token).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType, &m.UpdatedAt, &content)
	return m, content, err
}

func (r *Repository) GetFolderIDByToken(ctx context.Context, token string) (int64, error) {
	var folderID int64
	err := r.pool.QueryRow(ctx, `
		SELECT f.id
		FROM folder_public_links p
		JOIN folders f ON f.id = p.folder_id
		WHERE p.token = $1
		  AND p.revoked_at IS NULL
		  AND f.deleted_at IS NULL
		LIMIT 1
	`, token).Scan(&folderID)
	return folderID, err
}

func (r *Repository) IsDescendantFolder(ctx context.Context, rootFolderID int64, folderID int64) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		WITH RECURSIVE up AS (
			SELECT id, parent_id
			FROM folders
			WHERE id = $2 AND deleted_at IS NULL
			UNION ALL
			SELECT f.id, f.parent_id
			FROM folders f
			JOIN up u ON u.parent_id = f.id
			WHERE f.deleted_at IS NULL
		)
		SELECT EXISTS(SELECT 1 FROM up WHERE id = $1)
	`, rootFolderID, folderID).Scan(&ok)
	return ok, err
}

func (r *Repository) GetFolder(ctx context.Context, folderID int64) (folders.Folder, error) {
	var f folders.Folder
	err := r.pool.QueryRow(ctx, `
		SELECT id, parent_id, name, sort_order
		FROM folders
		WHERE id = $1 AND deleted_at IS NULL
	`, folderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder)
	return f, err
}
