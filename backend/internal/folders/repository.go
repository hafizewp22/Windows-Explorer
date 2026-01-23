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
		SELECT id, parent_id, name, sort_order
		FROM folders
		ORDER BY parent_id NULLS FIRST, sort_order ASC, name ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListChildFolders(ctx context.Context, parentID int64) ([]Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, parent_id, name, sort_order
		FROM folders
		WHERE parent_id = $1
		ORDER BY sort_order ASC, name ASC, id ASC
	`, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Folder, 0)
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) ListFilesByFolder(ctx context.Context, folderID int64) ([]File, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, folder_id, name, size_bytes, mime_type
		FROM files
		WHERE folder_id = $1
		ORDER BY name ASC, id ASC
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]File, 0)
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.FolderID, &f.Name, &f.Size, &f.MimeType); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

func (r *Repository) Create(ctx context.Context, parentID *int64, name string) (int64, error) {
	insert := func() (int64, error) {
		var id int64
		if parentID == nil {
			err := r.pool.QueryRow(ctx, `
				INSERT INTO folders (parent_id, name, sort_order)
				VALUES (NULL, $1, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id IS NULL))
				RETURNING id
			`, name).Scan(&id)
			return id, err
		}

		err := r.pool.QueryRow(ctx, `
			INSERT INTO folders (parent_id, name, sort_order)
			VALUES ($1, $2, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id = $1))
			RETURNING id
		`, *parentID, name).Scan(&id)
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
		SELECT id, parent_id, name, sort_order
		FROM folders
		WHERE id = $1
	`, folderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder)
	return f, err
}

func (r *Repository) Move(ctx context.Context, folderID int64, newParentID *int64) error {
	if newParentID == nil {
		_, err := r.pool.Exec(ctx, `
			UPDATE folders
			SET parent_id = NULL,
				sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id IS NULL)
			WHERE id = $1
		`, folderID)
		return err
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE folders
		SET parent_id = $1,
			sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM folders WHERE parent_id = $1)
		WHERE id = $2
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
				WHERE parent_id IS NULL AND sort_order < $1
				ORDER BY sort_order DESC, id DESC
				LIMIT 1
			`, sortOrder).Scan(&neighborID, &neighborOrder)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
				WHERE parent_id = $1 AND sort_order < $2
				ORDER BY sort_order DESC, id DESC
				LIMIT 1
			`, *parentID, sortOrder).Scan(&neighborID, &neighborOrder)
		}
	} else {
		if parentID == nil {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
				WHERE parent_id IS NULL AND sort_order > $1
				ORDER BY sort_order ASC, id ASC
				LIMIT 1
			`, sortOrder).Scan(&neighborID, &neighborOrder)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT id, sort_order
				FROM folders
				WHERE parent_id = $1 AND sort_order > $2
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
	_, err := r.pool.Exec(ctx, `UPDATE folders SET name = $1 WHERE id = $2`, newName, folderID)
	return err
}

func (r *Repository) Delete(ctx context.Context, folderID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM folders WHERE id = $1`, folderID)
	return err
}
