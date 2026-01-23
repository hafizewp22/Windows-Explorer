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
		WHERE name ILIKE $1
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
		WHERE name ILIKE $1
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
