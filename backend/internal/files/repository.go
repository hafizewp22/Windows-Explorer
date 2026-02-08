package files

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Insert(ctx context.Context, folderID int64, name string, mimeType string, size int64, content []byte, createdBy int64) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO files (folder_id, name, mime_type, size_bytes, content, updated_at, created_by)
		VALUES ($1, $2, $3, $4, $5, now(), $6)
		RETURNING id
	`, folderID, name, mimeType, size, content, createdBy).Scan(&id)
	return id, err
}

func (r *Repository) GetActiveIDByFolderAndName(ctx context.Context, folderID int64, name string) (int64, bool, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		SELECT id
		FROM files
		WHERE folder_id = $1 AND name = $2 AND deleted_at IS NULL
		LIMIT 1
	`, folderID, name).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if err == pgx.ErrNoRows {
		return 0, false, nil
	}
	return 0, false, err
}

func (r *Repository) UpdateContent(ctx context.Context, fileID int64, mimeType string, size int64, content []byte) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE files
		SET mime_type = $1,
		    size_bytes = $2,
		    content = $3,
		    updated_at = now()
		WHERE id = $4 AND deleted_at IS NULL
	`, mimeType, size, content, fileID)
	return err
}

func (r *Repository) GetOwner(ctx context.Context, fileID int64) (int64, error) {
	var ownerID int64
	err := r.pool.QueryRow(ctx, `SELECT created_by FROM files WHERE id = $1`, fileID).Scan(&ownerID)
	return ownerID, err
}

func (r *Repository) GetMeta(ctx context.Context, fileID int64) (FileMeta, error) {
	var m FileMeta
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type,
		       to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at
		FROM files
		WHERE id = $1 AND deleted_at IS NULL
	`, fileID).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType, &m.UpdatedAt)
	return m, err
}

func (r *Repository) GetMetaAny(ctx context.Context, fileID int64) (FileMeta, error) {
	var m FileMeta
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type,
		       to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at
		FROM files
		WHERE id = $1
	`, fileID).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType, &m.UpdatedAt)
	return m, err
}

func (r *Repository) GetContent(ctx context.Context, fileID int64) (FileMeta, []byte, error) {
	var m FileMeta
	var content []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type,
		       to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at,
		       content
		FROM files
		WHERE id = $1 AND deleted_at IS NULL
	`, fileID).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType, &m.UpdatedAt, &content)
	return m, content, err
}

func (r *Repository) Move(ctx context.Context, fileID int64, toFolderID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET folder_id = $1, updated_at = now() WHERE id = $2 AND deleted_at IS NULL`, toFolderID, fileID)
	return err
}

func (r *Repository) Copy(ctx context.Context, fileID int64, toFolderID int64, createdBy int64) (int64, error) {
	var newID int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO files (folder_id, name, mime_type, size_bytes, content, updated_at, created_by)
		SELECT $1, name, mime_type, size_bytes, content, now(), $3
		FROM files
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING id
	`, toFolderID, fileID, createdBy).Scan(&newID)
	return newID, err
}

func (r *Repository) Rename(ctx context.Context, fileID int64, newName string) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET name = $1, updated_at = now() WHERE id = $2 AND deleted_at IS NULL`, newName, fileID)
	return err
}

func (r *Repository) RenameAny(ctx context.Context, fileID int64, newName string) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET name = $1, updated_at = now() WHERE id = $2`, newName, fileID)
	return err
}

func (r *Repository) Trash(ctx context.Context, fileID int64, deletedBy int64) (bool, error) {
	ct, err := r.pool.Exec(ctx, `
		UPDATE files
		SET deleted_at = now(), deleted_by = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, fileID, deletedBy)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

func (r *Repository) Restore(ctx context.Context, fileID int64) (bool, error) {
	// Only restore if the parent folder is not trashed.
	ct, err := r.pool.Exec(ctx, `
		UPDATE files
		SET deleted_at = NULL, deleted_by = NULL, updated_at = now()
		WHERE id = $1
		  AND deleted_at IS NOT NULL
		  AND EXISTS (
			SELECT 1
			FROM folders f
			WHERE f.id = files.folder_id AND f.deleted_at IS NULL
		  )
	`, fileID)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

func (r *Repository) DeletePermanent(ctx context.Context, fileID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM files WHERE id = $1`, fileID)
	return err
}
