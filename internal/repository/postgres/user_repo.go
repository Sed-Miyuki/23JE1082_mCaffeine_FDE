package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"pep-po-tool/internal/domain"
)

// UserRepo implements service.UserRepository backed by PostgreSQL.
type UserRepo struct {
	db DBTX
}

// NewUserRepo constructs a UserRepo bound to db (pool or tx).
func NewUserRepo(db DBTX) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) FindByUsernameOrEmail(ctx context.Context, login string) (*domain.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(login))
	if normalized == "" {
		return nil, domain.ErrNotFound
	}

	const q = `
		SELECT id::text, username, email, password_hash, is_creator, is_approver, created_at
		FROM users
		WHERE LOWER(username) = $1 OR LOWER(email) = $1
		LIMIT 1
	`

	var u domain.User
	err := r.db.QueryRow(ctx, q, normalized).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.IsCreator, &u.IsApprover, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by login: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	const q = `
		SELECT id::text, username, email, password_hash, is_creator, is_approver, created_at
		FROM users
		WHERE id = $1::uuid
		LIMIT 1
	`

	var u domain.User
	err := r.db.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.IsCreator, &u.IsApprover, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) Upsert(ctx context.Context, user domain.User) (*domain.User, error) {
	const q = `
		INSERT INTO users (username, email, password_hash, is_creator, is_approver)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (username) DO UPDATE SET
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			is_creator = EXCLUDED.is_creator,
			is_approver = EXCLUDED.is_approver
		RETURNING id::text, username, email, password_hash, is_creator, is_approver, created_at
	`

	var out domain.User
	err := r.db.QueryRow(ctx, q,
		strings.TrimSpace(user.Username),
		strings.TrimSpace(user.Email),
		user.PasswordHash,
		user.IsCreator,
		user.IsApprover,
	).Scan(&out.ID, &out.Username, &out.Email, &out.PasswordHash, &out.IsCreator, &out.IsApprover, &out.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("upsert user: %w", err)
	}
	return &out, nil
}
