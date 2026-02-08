package folders

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

type RestoreTarget struct {
	Name          string
	ParentID      *int64
	ParentTrashed bool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func isDuplicateKey(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	if pgErr.Code != "23505" {
		return false
	}
	if constraintName == "" {
		return true
	}
	return pgErr.ConstraintName == constraintName
}

func (r *Repository) repairFolderIDSequence(ctx context.Context) error {
	// When rows are inserted with explicit IDs (imports/restores/manual edits), the sequence
	// behind a SERIAL/IDENTITY column can get out-of-sync, causing duplicate key errors on INSERT.
	// This aligns the sequence to MAX(id) so the next INSERT picks an unused id.
	_, err := r.pool.Exec(ctx, `
		SELECT setval(
			pg_get_serial_sequence('folders', 'id'),
			COALESCE((SELECT MAX(id) FROM folders), 0),
			true
		)
	`)
	return err
}

func (r *Repository) ListFolders(ctx context.Context) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, parent_id, name, created_by, color, sort_order
		FROM folders
		WHERE deleted_at IS NULL
		ORDER BY parent_id NULLS FIRST, sort_order ASC, name ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListFoldersForUser(ctx context.Context, userID int64) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE base AS (
			SELECT id, parent_id, name, sort_order
			FROM folders
			WHERE created_by = $1 AND deleted_at IS NULL
			UNION
			SELECT f.id, f.parent_id, f.name, f.sort_order
			FROM folders f
			JOIN folder_shares s ON s.folder_id = f.id
			WHERE s.user_id = $1 AND f.deleted_at IS NULL
			UNION
			SELECT c.id, c.parent_id, c.name, c.sort_order
			FROM folders c
			JOIN base b ON c.parent_id = b.id
			WHERE c.deleted_at IS NULL
		),
		ids AS (
			SELECT DISTINCT id FROM base
		)
		SELECT f.id,
		       CASE
		         WHEN f.parent_id IS NOT NULL AND EXISTS (SELECT 1 FROM ids p WHERE p.id = f.parent_id)
		           THEN f.parent_id
		         ELSE NULL
		       END AS parent_id,
		       f.name,
		       f.created_by,
		       f.color,
		       f.sort_order
		FROM folders f
		JOIN ids i ON i.id = f.id
		ORDER BY parent_id NULLS FIRST, sort_order ASC, name ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListOwnedFoldersForUser(ctx context.Context, userID int64) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE base AS (
			SELECT id, parent_id, name, sort_order
			FROM folders
			WHERE created_by = $1 AND deleted_at IS NULL
			UNION
			SELECT c.id, c.parent_id, c.name, c.sort_order
			FROM folders c
			JOIN base b ON c.parent_id = b.id
			WHERE c.deleted_at IS NULL
		),
		ids AS (
			SELECT DISTINCT id FROM base
		)
		SELECT f.id,
		       CASE
		         WHEN f.parent_id IS NOT NULL AND EXISTS (SELECT 1 FROM ids p WHERE p.id = f.parent_id)
		           THEN f.parent_id
		         ELSE NULL
		       END AS parent_id,
		       f.name,
		       f.created_by,
		       f.color,
		       f.sort_order
		FROM folders f
		JOIN ids i ON i.id = f.id
		ORDER BY parent_id NULLS FIRST, sort_order ASC, name ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListSharedFoldersForUser(ctx context.Context, userID int64) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE base AS (
			SELECT f.id, f.parent_id, f.name, f.sort_order
			FROM folders f
			JOIN folder_shares s ON s.folder_id = f.id
			WHERE s.user_id = $1 AND f.created_by <> $1 AND f.deleted_at IS NULL
			UNION
			SELECT c.id, c.parent_id, c.name, c.sort_order
			FROM folders c
			JOIN base b ON c.parent_id = b.id
			WHERE c.deleted_at IS NULL
		),
		ids AS (
			SELECT DISTINCT id FROM base
		)
		SELECT f.id,
		       CASE
		         WHEN f.parent_id IS NOT NULL AND EXISTS (SELECT 1 FROM ids p WHERE p.id = f.parent_id)
		           THEN f.parent_id
		         ELSE NULL
		       END AS parent_id,
		       f.name,
		       f.created_by,
		       f.color,
		       f.sort_order
		FROM folders f
		JOIN ids i ON i.id = f.id
		ORDER BY parent_id NULLS FIRST, sort_order ASC, name ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListChildFolders(ctx context.Context, parentID int64) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT f.id,
		       f.parent_id,
		       f.name,
		       f.created_by,
		       f.color,
		       f.sort_order,
		       to_char(f.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS created_at,
		       (
		         (SELECT COUNT(*) FROM folders c WHERE c.parent_id = f.id AND c.deleted_at IS NULL) +
		         (SELECT COUNT(*) FROM files   x WHERE x.folder_id = f.id AND x.deleted_at IS NULL)
		       ) AS items_count,
		       EXISTS (SELECT 1 FROM folder_shares s WHERE s.folder_id = f.id) AS shared
		FROM folders f
		WHERE f.parent_id = $1 AND f.deleted_at IS NULL
		ORDER BY sort_order ASC, name ASC, id ASC
	`, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder, &f.CreatedAt, &f.ItemsCount, &f.Shared); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListFilesByFolder(ctx context.Context, folderID int64) ([]File, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT f.id,
		       f.folder_id,
		       f.name,
		       f.created_by,
		       f.size_bytes,
		       f.mime_type,
		       to_char(f.updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at,
		       EXISTS (SELECT 1 FROM file_shares s WHERE s.file_id = f.id) AS shared
		FROM files f
		WHERE f.folder_id = $1 AND f.deleted_at IS NULL
		ORDER BY name ASC, id ASC
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]File, 0)
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.FolderID, &f.Name, &f.OwnerID, &f.Size, &f.MimeType, &f.UpdatedAt, &f.Shared); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListSharedFilesForUser(ctx context.Context, userID int64) ([]File, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT f.id,
		       f.folder_id,
		       f.name,
		       f.created_by,
		       f.size_bytes,
		       f.mime_type,
		       to_char(f.updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS updated_at,
		       TRUE AS shared
		FROM files f
		JOIN file_shares s ON s.file_id = f.id
		WHERE s.user_id = $1 AND f.created_by <> $1 AND f.deleted_at IS NULL
		ORDER BY f.updated_at DESC, f.id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]File, 0)
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.FolderID, &f.Name, &f.OwnerID, &f.Size, &f.MimeType, &f.UpdatedAt, &f.Shared); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) Create(ctx context.Context, parentID *int64, name string, createdBy int64) (int64, error) {
	insert := func() (int64, error) {
		var id int64
		if parentID == nil {
			err := r.pool.QueryRow(ctx, `
				INSERT INTO folders (parent_id, name, sort_order, created_by)
				VALUES (NULL, $1, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id IS NULL AND deleted_at IS NULL), $2)
				RETURNING id
			`, name, createdBy).Scan(&id)
			return id, err
		}

		err := r.pool.QueryRow(ctx, `
			INSERT INTO folders (parent_id, name, sort_order, created_by)
			VALUES ($1, $2, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id = $1 AND deleted_at IS NULL), $3)
			RETURNING id
		`, *parentID, name, createdBy).Scan(&id)
		return id, err
	}

	id, err := insert()
	if err == nil {
		return id, nil
	}

	// If the folders id sequence is out-of-sync, repair it once and retry.
	if isDuplicateKey(err, "folders_pkey") {
		if repairErr := r.repairFolderIDSequence(ctx); repairErr == nil {
			id2, err2 := insert()
			if err2 == nil {
				return id2, nil
			}
			return id2, err2
		}
	}

	return id, err
}

func (r *Repository) GetFolder(ctx context.Context, folderID int64) (Folder, error) {
	var f Folder
	err := r.pool.QueryRow(ctx, `
		SELECT id, parent_id, name, created_by, color, sort_order
		FROM folders
		WHERE id = $1 AND deleted_at IS NULL
	`, folderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder)
	return f, err
}

func (r *Repository) GetFolderWithMeta(ctx context.Context, folderID int64) (Folder, error) {
	var f Folder
	err := r.pool.QueryRow(ctx, `
		SELECT f.id,
		       f.parent_id,
		       f.name,
		       f.created_by,
		       f.color,
		       f.sort_order,
		       to_char(f.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF') AS created_at,
		       (
		         (SELECT COUNT(*) FROM folders c WHERE c.parent_id = f.id AND c.deleted_at IS NULL) +
		         (SELECT COUNT(*) FROM files   x WHERE x.folder_id = f.id AND x.deleted_at IS NULL)
		       ) AS items_count,
		       EXISTS (SELECT 1 FROM folder_shares s WHERE s.folder_id = f.id) AS shared
		FROM folders f
		WHERE f.id = $1 AND f.deleted_at IS NULL
	`, folderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder, &f.CreatedAt, &f.ItemsCount, &f.Shared)
	return f, err
}

func (r *Repository) GetFolderAny(ctx context.Context, folderID int64) (Folder, error) {
	var f Folder
	err := r.pool.QueryRow(ctx, `
		SELECT id, parent_id, name, created_by, color, sort_order
		FROM folders
		WHERE id = $1
	`, folderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.OwnerID, &f.Color, &f.SortOrder)
	return f, err
}

func (r *Repository) GetRestoreTarget(ctx context.Context, folderID int64) (RestoreTarget, error) {
	var t RestoreTarget
	err := r.pool.QueryRow(ctx, `
		SELECT f.name,
		       f.parent_id,
		       EXISTS(SELECT 1 FROM folders p WHERE p.id = f.parent_id AND p.deleted_at IS NOT NULL) AS parent_trashed
		FROM folders f
		WHERE f.id = $1
	`, folderID).Scan(&t.Name, &t.ParentID, &t.ParentTrashed)
	return t, err
}

func (r *Repository) ActiveNameExists(ctx context.Context, parentID *int64, name string) (bool, error) {
	if parentID == nil {
		var exists bool
		err := r.pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM folders
				WHERE parent_id IS NULL AND name = $1 AND deleted_at IS NULL
			)
		`, name).Scan(&exists)
		return exists, err
	}
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM folders
			WHERE parent_id = $1 AND name = $2 AND deleted_at IS NULL
		)
	`, *parentID, name).Scan(&exists)
	return exists, err
}

func (r *Repository) RenameAny(ctx context.Context, folderID int64, newName string) error {
	_, err := r.pool.Exec(ctx, `UPDATE folders SET name = $1 WHERE id = $2`, newName, folderID)
	return err
}

func (r *Repository) GetOwner(ctx context.Context, folderID int64) (int64, error) {
	var ownerID int64
	err := r.pool.QueryRow(ctx, `SELECT created_by FROM folders WHERE id = $1`, folderID).Scan(&ownerID)
	return ownerID, err
}

func (r *Repository) Move(ctx context.Context, folderID int64, newParentID *int64) error {
	if newParentID == nil {
		_, err := r.pool.Exec(ctx, `
			UPDATE folders
			SET parent_id = NULL,
				sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id IS NULL AND deleted_at IS NULL)
			WHERE id = $1 AND deleted_at IS NULL
		`, folderID)
		return err
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE folders
		SET parent_id = $1,
			sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id = $1 AND deleted_at IS NULL)
		WHERE id = $2 AND deleted_at IS NULL
	`, *newParentID, folderID)
	return err
}

func (r *Repository) ReorderUp(ctx context.Context, folderID int64) error {
	return r.reorderSwap(ctx, folderID, "up")
}

func (r *Repository) ReorderDown(ctx context.Context, folderID int64) error {
	return r.reorderSwap(ctx, folderID, "down")
}

func (r *Repository) reorderSwap(ctx context.Context, folderID int64, direction string) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var parentID *int64
	var sortOrder int64
	if err := tx.QueryRow(ctx, `SELECT parent_id, sort_order FROM folders WHERE id = $1`, folderID).Scan(&parentID, &sortOrder); err != nil {
		return err
	}

	var neighborID int64
	var neighborOrder int64
	if direction == "up" {
		if parentID == nil {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
				WHERE parent_id IS NULL AND deleted_at IS NULL AND sort_order < $1
				ORDER BY sort_order DESC, id DESC
				LIMIT 1
			`, sortOrder).Scan(&neighborID, &neighborOrder)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
					WHERE parent_id = $1 AND deleted_at IS NULL AND sort_order < $2
				ORDER BY sort_order DESC, id DESC
				LIMIT 1
			`, *parentID, sortOrder).Scan(&neighborID, &neighborOrder)
		}
	} else {
		if parentID == nil {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
					WHERE parent_id IS NULL AND deleted_at IS NULL AND sort_order > $1
				ORDER BY sort_order ASC, id ASC
				LIMIT 1
			`, sortOrder).Scan(&neighborID, &neighborOrder)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
					WHERE parent_id = $1 AND deleted_at IS NULL AND sort_order > $2
				ORDER BY sort_order ASC, id ASC
				LIMIT 1
			`, *parentID, sortOrder).Scan(&neighborID, &neighborOrder)
		}
	}

	if err != nil {
		// No neighbor -> nothing to do
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE folders SET sort_order = $1 WHERE id = $2`, neighborOrder, folderID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE folders SET sort_order = $1 WHERE id = $2`, sortOrder, neighborID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

func (r *Repository) Rename(ctx context.Context, folderID int64, newName string) error {
	_, err := r.pool.Exec(ctx, `UPDATE folders SET name = $1 WHERE id = $2 AND deleted_at IS NULL`, newName, folderID)
	return err
}

func (r *Repository) UpdateColor(ctx context.Context, folderID int64, color *string) error {
	_, err := r.pool.Exec(ctx, `UPDATE folders SET color = $1 WHERE id = $2 AND deleted_at IS NULL`, color, folderID)
	return err
}

func (r *Repository) TrashSubtree(ctx context.Context, folderID int64, deletedBy int64) error {
	// Trash folder + all descendant folders/files.
	_, err := r.pool.Exec(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id
			FROM folders
			WHERE id = $1 AND deleted_at IS NULL
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN sub s ON f.parent_id = s.id
			WHERE f.deleted_at IS NULL
		)
		UPDATE folders
		SET deleted_at = now(), deleted_by = $2
		WHERE id IN (SELECT id FROM sub)
	`, folderID, deletedBy)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN sub s ON f.parent_id = s.id
		)
		UPDATE files
		SET deleted_at = now(), deleted_by = $2
		WHERE folder_id IN (SELECT id FROM sub) AND deleted_at IS NULL
	`, folderID, deletedBy)
	return err
}

func (r *Repository) RestoreSubtree(ctx context.Context, folderID int64) error {
	// Restore folder + descendants. If the parent is still trashed, detach restored root.
	_, err := r.pool.Exec(ctx, `
		WITH parent_state AS (
			SELECT f.parent_id AS pid,
			       EXISTS(SELECT 1 FROM folders p WHERE p.id = f.parent_id AND p.deleted_at IS NOT NULL) AS parent_trashed
			FROM folders f
			WHERE f.id = $1
		),
		rec AS (
			SELECT id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT c.id
			FROM folders c
			JOIN rec r ON c.parent_id = r.id
		)
		UPDATE folders
		SET deleted_at = NULL,
		    deleted_by = NULL,
		    parent_id = CASE
		      WHEN folders.id = $1 AND (SELECT parent_trashed FROM parent_state) THEN NULL
		      ELSE folders.parent_id
		    END
		WHERE id IN (SELECT id FROM rec)
	`, folderID)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN sub s ON f.parent_id = s.id
		)
		UPDATE files
		SET deleted_at = NULL, deleted_by = NULL
		WHERE folder_id IN (SELECT id FROM sub)
	`, folderID)
	return err
}

func (r *Repository) DeletePermanentSubtree(ctx context.Context, folderID int64) error {
	// Delete files first, then folders.
	_, err := r.pool.Exec(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN sub s ON f.parent_id = s.id
		)
		DELETE FROM files
		WHERE folder_id IN (SELECT id FROM sub)
	`, folderID)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id
			FROM folders
			WHERE id = $1
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN sub s ON f.parent_id = s.id
		)
		DELETE FROM folders
		WHERE id IN (SELECT id FROM sub)
	`, folderID)
	return err
}
