package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"pep-po-tool/internal/domain"
)

// RefreshTokenRepo implements service.RefreshTokenRepository backed by PostgreSQL.
type RefreshTokenRepo struct {
	db DBTX
}

// NewRefreshTokenRepo constructs a RefreshTokenRepo bound to db (pool or tx).
func NewRefreshTokenRepo(dbConn DBTX) *RefreshTokenRepo {
	return &RefreshTokenRepo{db: dbConn}
}

func (r *RefreshTokenRepo) Create(ctx context.Context, token domain.RefreshToken) (*domain.RefreshToken, error) {
	const q = `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3)
		RETURNING id::text, created_at
	`
	err := r.db.QueryRow(ctx, q, token.UserID, token.TokenHash, token.ExpiresAt).Scan(&token.ID, &token.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create refresh token: %w", err)
	}
	return &token, nil
}

func (r *RefreshTokenRepo) GetByHashForUpdate(ctx context.Context, tokenHash string) (*domain.RefreshToken, error) {
	const q = `
		SELECT id::text, user_id::text, token_hash, expires_at, revoked_at, replaced_by::text, created_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`
	var rt domain.RefreshToken
	err := r.db.QueryRow(ctx, q, tokenHash).Scan(
		&rt.ID, &rt.UserID, &rt.TokenHash, &rt.ExpiresAt, &rt.RevokedAt, &rt.ReplacedBy, &rt.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get refresh token: %w", err)
	}
	return &rt, nil
}

func (r *RefreshTokenRepo) Revoke(ctx context.Context, tokenID string, replacedByID *string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = NOW(),
			replaced_by = $2::uuid
		WHERE id = $1::uuid AND revoked_at IS NULL
	`
	if _, err := r.db.Exec(ctx, q, tokenID, replacedByID); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

func (r *RefreshTokenRepo) RevokeByHash(ctx context.Context, tokenHash string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE token_hash = $1 AND revoked_at IS NULL
	`
	if _, err := r.db.Exec(ctx, q, tokenHash); err != nil {
		return fmt.Errorf("revoke refresh token by hash: %w", err)
	}
	return nil
}

func (r *RefreshTokenRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE user_id = $1::uuid AND revoked_at IS NULL
	`
	if _, err := r.db.Exec(ctx, q, userID); err != nil {
		return fmt.Errorf("revoke all user refresh tokens: %w", err)
	}
	return nil
}
