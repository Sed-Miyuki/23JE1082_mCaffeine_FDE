package postgres

import (
	"context"
	"fmt"

	"pep-po-tool/internal/domain"
)

// HistoryRepo implements append-only persistence for po_action_history.
type HistoryRepo struct {
	db DBTX
}

// NewHistoryRepo constructs a HistoryRepo bound to db (pool or tx).
func NewHistoryRepo(dbConn DBTX) *HistoryRepo {
	return &HistoryRepo{db: dbConn}
}

func (r *HistoryRepo) Append(ctx context.Context, entry domain.ActionHistory) (*domain.ActionHistory, error) {
	const q = `
		INSERT INTO po_action_history (
			po_id, actor_id, actor_username, action, from_status, to_status, remark
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)
		RETURNING id::text, created_at
	`

	err := r.db.QueryRow(ctx, q,
		entry.POID,
		entry.ActorID,
		entry.ActorUsername,
		string(entry.Action),
		entry.FromStatus,
		string(entry.ToStatus),
		entry.Remark,
	).Scan(&entry.ID, &entry.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("append action history: %w", err)
	}
	return &entry, nil
}

func (r *HistoryRepo) ListByPOID(ctx context.Context, poID string) ([]domain.ActionHistory, error) {
	const q = `
		SELECT id::text, po_id::text, actor_id::text, actor_username, action, from_status, to_status, remark, created_at
		FROM po_action_history
		WHERE po_id = $1::uuid
		ORDER BY created_at ASC
	`

	rows, err := r.db.Query(ctx, q, poID)
	if err != nil {
		return nil, fmt.Errorf("list action history: %w", err)
	}
	defer rows.Close()

	var list []domain.ActionHistory
	for rows.Next() {
		var h domain.ActionHistory
		var action string
		var toStatus string
		if err := rows.Scan(
			&h.ID, &h.POID, &h.ActorID, &h.ActorUsername,
			&action, &h.FromStatus, &toStatus, &h.Remark, &h.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan action history: %w", err)
		}
		h.Action = domain.ActionType(action)
		h.ToStatus = domain.POStatus(toStatus)
		list = append(list, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate action history: %w", err)
	}
	if list == nil {
		list = []domain.ActionHistory{}
	}
	return list, nil
}
