package trash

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

func (r *Repository) ListForUser(ctx context.Context, userID int64, limit int) (Response, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}

	resp := Response{Folders: []FolderItem{}, Files: []FileItem{}}

	folderRows, err := r.pool.Query(ctx, `
		SELECT id, parent_id, name,
		       to_char(deleted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS deleted_at,
		       deleted_by
		FROM folders
		WHERE created_by = $1 AND deleted_at IS NOT NULL
		ORDER BY deleted_at DESC, id DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return Response{}, err
	}
	defer folderRows.Close()
	for folderRows.Next() {
		var it FolderItem
		if err := folderRows.Scan(&it.ID, &it.ParentID, &it.Name, &it.DeletedAt, &it.DeletedBy); err != nil {
			return Response{}, err
		}
		resp.Folders = append(resp.Folders, it)
	}
	if err := folderRows.Err(); err != nil {
		return Response{}, err
	}

	fileRows, err := r.pool.Query(ctx, `
		SELECT id, folder_id, name, mime_type, size_bytes,
		       to_char(deleted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS deleted_at,
		       deleted_by
		FROM files
		WHERE created_by = $1 AND deleted_at IS NOT NULL
		ORDER BY deleted_at DESC, id DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return Response{}, err
	}
	defer fileRows.Close()
	for fileRows.Next() {
		var it FileItem
		if err := fileRows.Scan(&it.ID, &it.FolderID, &it.Name, &it.MimeType, &it.SizeBytes, &it.DeletedAt, &it.DeletedBy); err != nil {
			return Response{}, err
		}
		resp.Files = append(resp.Files, it)
	}
	if err := fileRows.Err(); err != nil {
		return Response{}, err
	}

	return resp, nil
}
