package activity

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Log(ctx context.Context, resourceType string, resourceID int64, action string, actorID *int64, details any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO activity_logs (resource_type, resource_id, action, actor_id, details)
		VALUES ($1, $2, $3, $4, $5::jsonb)
	`, resourceType, resourceID, action, actorID, string(b))
	return err
}

type Entry struct {
	ID           int64           `json:"id"`
	ResourceType string          `json:"resourceType"`
	ResourceID   int64           `json:"resourceId"`
	Action       string          `json:"action"`
	Actor        *Actor          `json:"actor"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    string          `json:"createdAt"`
}

type Actor struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}

func (r *Repository) ListForResource(ctx context.Context, resourceType string, resourceID int64, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	rows, err := r.pool.Query(ctx, `
		SELECT l.id,
		       l.resource_type,
		       l.resource_id,
		       l.action,
		       u.id,
		       u.email,
		       u.display_name,
		       l.details,
		       to_char(l.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM activity_logs l
		LEFT JOIN users u ON u.id = l.actor_id
		WHERE l.resource_type = $1 AND l.resource_id = $2
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $3
	`, resourceType, resourceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		var actorID *int64
		var actorEmail *string
		var actorName *string
		if err := rows.Scan(&e.ID, &e.ResourceType, &e.ResourceID, &e.Action, &actorID, &actorEmail, &actorName, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		if actorID != nil {
			e.Actor = &Actor{ID: *actorID}
			if actorEmail != nil {
				e.Actor.Email = *actorEmail
			}
			if actorName != nil {
				e.Actor.DisplayName = *actorName
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) ListNotificationsForUser(ctx context.Context, userID int64, since *string, limit int, includeSelf bool) ([]Entry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	// `since` is expected to be RFC3339 (same format returned by to_char in other queries).
	// We parse it in SQL with cast to timestamptz; invalid casts will error and be returned.
	// Filtering rules:
	// - share/unshare where details.targetUserId == user
	// - any activity on folders/files owned by user (created_by)
	// - optionally exclude actions performed by the user
	rows, err := r.pool.Query(ctx, `
		SELECT l.id,
		       l.resource_type,
		       l.resource_id,
		       l.action,
		       u.id,
		       u.email,
		       u.display_name,
		       l.details,
		       to_char(l.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM activity_logs l
		LEFT JOIN users u ON u.id = l.actor_id
		WHERE (
			(l.action IN ('share','unshare') AND (l.details->>'targetUserId')::bigint = $1)
			OR (l.resource_type = 'folder' AND EXISTS(
				SELECT 1 FROM folders f WHERE f.id = l.resource_id AND f.created_by = $1
			))
			OR (l.resource_type = 'file' AND EXISTS(
				SELECT 1 FROM files fi WHERE fi.id = l.resource_id AND fi.created_by = $1
			))
		)
		AND ($2::timestamptz IS NULL OR l.created_at > $2::timestamptz)
		AND ($3 OR l.actor_id IS DISTINCT FROM $1)
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $4
	`, userID, since, includeSelf, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		var actorID *int64
		var actorEmail *string
		var actorName *string
		if err := rows.Scan(&e.ID, &e.ResourceType, &e.ResourceID, &e.Action, &actorID, &actorEmail, &actorName, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		if actorID != nil {
			e.Actor = &Actor{ID: *actorID}
			if actorEmail != nil {
				e.Actor.Email = *actorEmail
			}
			if actorName != nil {
				e.Actor.DisplayName = *actorName
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
