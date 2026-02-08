package search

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

type FolderHit struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parentId"`
	Name     string `json:"name"`
}

type FileHit struct {
	ID       int64  `json:"id"`
	FolderID int64  `json:"folderId"`
	Name     string `json:"name"`
	Size     int64  `json:"sizeBytes"`
	MimeType string `json:"mimeType"`
}

type SearchResponse struct {
	Folders []FolderHit `json:"folders"`
	Files   []FileHit   `json:"files"`
}

func (r *Repository) Search(ctx context.Context, q string, limit int) (SearchResponse, error) {
	like := "%" + q + "%"

	folders := make([]FolderHit, 0)
	rows, err := r.pool.Query(ctx, `
		SELECT id, parent_id, name
		FROM folders
		WHERE deleted_at IS NULL AND name ILIKE $1
		ORDER BY name ASC
		LIMIT $2
	`, like, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	for rows.Next() {
		var h FolderHit
		if err := rows.Scan(&h.ID, &h.ParentID, &h.Name); err != nil {
			rows.Close()
			return SearchResponse{}, err
		}
		folders = append(folders, h)
	}
	rows.Close()

	files := make([]FileHit, 0)
	rows2, err := r.pool.Query(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type
		FROM files
		WHERE deleted_at IS NULL AND name ILIKE $1
		ORDER BY name ASC
		LIMIT $2
	`, like, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	for rows2.Next() {
		var h FileHit
		if err := rows2.Scan(&h.ID, &h.FolderID, &h.Name, &h.Size, &h.MimeType); err != nil {
			rows2.Close()
			return SearchResponse{}, err
		}
		files = append(files, h)
	}
	rows2.Close()

	return SearchResponse{Folders: folders, Files: files}, nil
}

func (r *Repository) SearchForUser(ctx context.Context, q string, limit int, userID int64) (SearchResponse, error) {
	like := "%" + q + "%"

	folders := make([]FolderHit, 0)
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE accessible_folders AS (
			SELECT id, parent_id, name
			FROM folders
			WHERE created_by = $1 AND deleted_at IS NULL
			UNION
			SELECT f.id, f.parent_id, f.name
			FROM folders f
			JOIN folder_shares s ON s.folder_id = f.id
			WHERE s.user_id = $1 AND f.deleted_at IS NULL
			UNION
			SELECT c.id, c.parent_id, c.name
			FROM folders c
			JOIN accessible_folders af ON c.parent_id = af.id
			WHERE c.deleted_at IS NULL
		)
		SELECT id, parent_id, name
		FROM accessible_folders
		WHERE name ILIKE $2
		ORDER BY name ASC
		LIMIT $3
	`, userID, like, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	for rows.Next() {
		var h FolderHit
		if err := rows.Scan(&h.ID, &h.ParentID, &h.Name); err != nil {
			rows.Close()
			return SearchResponse{}, err
		}
		folders = append(folders, h)
	}
	rows.Close()

	files := make([]FileHit, 0)
	rows2, err := r.pool.Query(ctx, `
		WITH RECURSIVE accessible_folders AS (
			SELECT id
			FROM folders
			WHERE created_by = $1 AND deleted_at IS NULL
			UNION
			SELECT f.id
			FROM folders f
			JOIN folder_shares s ON s.folder_id = f.id
			WHERE s.user_id = $1 AND f.deleted_at IS NULL
			UNION
			SELECT c.id
			FROM folders c
			JOIN accessible_folders af ON c.parent_id = af.id
			WHERE c.deleted_at IS NULL
		)
		SELECT f.id, f.folder_id, f.name, f.size_bytes, f.mime_type
		FROM files f
		WHERE (
			f.created_by = $1
			OR EXISTS (SELECT 1 FROM file_shares fs WHERE fs.file_id = f.id AND fs.user_id = $1)
			OR EXISTS (SELECT 1 FROM accessible_folders af WHERE af.id = f.folder_id)
		)
		AND f.deleted_at IS NULL
		AND f.name ILIKE $2
		ORDER BY f.name ASC
		LIMIT $3
	`, userID, like, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	for rows2.Next() {
		var h FileHit
		if err := rows2.Scan(&h.ID, &h.FolderID, &h.Name, &h.Size, &h.MimeType); err != nil {
			rows2.Close()
			return SearchResponse{}, err
		}
		files = append(files, h)
	}
	rows2.Close()

	return SearchResponse{Folders: folders, Files: files}, nil
}
