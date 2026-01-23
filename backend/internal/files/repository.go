package files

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

func (r *Repository) Insert(ctx context.Context, folderID int64, name string, mimeType string, size int64, content []byte) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO files (folder_id, name, mime_type, size_bytes, content, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		RETURNING id
	`, folderID, name, mimeType, size, content).Scan(&id)
	return id, err
}

func (r *Repository) GetMeta(ctx context.Context, fileID int64) (FileMeta, error) {
	var m FileMeta
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type
		FROM files
		WHERE id = $1
	`, fileID).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType)
	return m, err
}

func (r *Repository) GetContent(ctx context.Context, fileID int64) (FileMeta, []byte, error) {
	var m FileMeta
	var content []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type, content
		FROM files
		WHERE id = $1
	`, fileID).Scan(&m.ID, &m.FolderID, &m.Name, &m.Size, &m.MimeType, &content)
	return m, content, err
}

func (r *Repository) Move(ctx context.Context, fileID int64, toFolderID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET folder_id = $1, updated_at = now() WHERE id = $2`, toFolderID, fileID)
	return err
}

func (r *Repository) Copy(ctx context.Context, fileID int64, toFolderID int64) (int64, error) {
	var newID int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO files (folder_id, name, mime_type, size_bytes, content, updated_at)
		SELECT $1, name, mime_type, size_bytes, content, now()
		FROM files
		WHERE id = $2
		RETURNING id
	`, toFolderID, fileID).Scan(&newID)
	return newID, err
}

func (r *Repository) Rename(ctx context.Context, fileID int64, newName string) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET name = $1, updated_at = now() WHERE id = $2`, newName, fileID)
	return err
}

func (r *Repository) Delete(ctx context.Context, fileID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM files WHERE id = $1`, fileID)
	return err
}
