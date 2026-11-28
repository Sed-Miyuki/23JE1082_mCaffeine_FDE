package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"pep-po-tool/internal/db"
	"pep-po-tool/internal/service"
)

// PostgresTxRunner adapts db.TxManager to service.TxRunner.
type PostgresTxRunner struct {
	txManager *db.TxManager
}

// NewPostgresTxRunner constructs a PostgresTxRunner.
func NewPostgresTxRunner(txManager *db.TxManager) *PostgresTxRunner {
	return &PostgresTxRunner{txManager: txManager}
}

// RunInTx executes fn with repositories bound to an active pgx.Tx.
func (r *PostgresTxRunner) RunInTx(ctx context.Context, fn func(ctx context.Context, repos service.TxRepos) error) error {
	return r.txManager.WithTx(ctx, func(tx pgx.Tx) error {
		repos := service.TxRepos{
			Users:         NewUserRepo(tx),
			RefreshTokens: NewRefreshTokenRepo(tx),
			POs:           NewPORepo(tx),
			History:       NewHistoryRepo(tx),
		}
		return fn(ctx, repos)
	})
}
