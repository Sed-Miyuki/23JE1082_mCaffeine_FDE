package service

import (
	"context"

	"pep-po-tool/internal/domain"
)

// UserRepository defines persistence operations for users.
type UserRepository interface {
	FindByUsernameOrEmail(ctx context.Context, login string) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	Upsert(ctx context.Context, user domain.User) (*domain.User, error)
}

// RefreshTokenRepository defines persistence operations for revocable refresh tokens.
type RefreshTokenRepository interface {
	Create(ctx context.Context, token domain.RefreshToken) (*domain.RefreshToken, error)
	GetByHashForUpdate(ctx context.Context, tokenHash string) (*domain.RefreshToken, error)
	Revoke(ctx context.Context, tokenID string, replacedByID *string) error
	RevokeByHash(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID string) error
}

// PORepository defines persistence operations for purchase orders and line items.
type PORepository interface {
	Create(ctx context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error)
	Update(ctx context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error)
	ReplaceLineItems(ctx context.Context, poID string, items []domain.LineItem) error
	GetByID(ctx context.Context, id string) (*domain.PurchaseOrder, error)
	GetByIDForUpdate(ctx context.Context, id string) (*domain.PurchaseOrder, error)
	ListVisible(ctx context.Context, user domain.AuthUser, scope string) ([]domain.PurchaseOrder, error)
	ExistsPONumber(ctx context.Context, poNumber string, excludePOID string) (bool, error)
	UpdatePDF(ctx context.Context, poID, storageKey, filename string) error
	DeleteDraft(ctx context.Context, poID, creatorID string) (bool, error)
	ResetAllData(ctx context.Context) ([]string, error)
	TransitionToSubmitted(ctx context.Context, poID, creatorID string, totalsMatch bool, calculatedTotalPaise *int64, warning string) (bool, error)
	TransitionDecision(ctx context.Context, poID, approverID string, targetStatus domain.POStatus) (bool, error)
}

// ObjectStorage stores and generates temporary signed links for uploaded PO PDFs.
type ObjectStorage interface {
	IsConfigured() bool
	UploadPDF(ctx context.Context, objectKey string, data []byte, contentType string) error
	CreateSignedURL(ctx context.Context, objectKey string, expiresInSeconds int) (string, error)
	DeletePDF(ctx context.Context, objectKey string) error
}

// HistoryRepository defines append-only persistence operations for PO audit history.
type HistoryRepository interface {
	Append(ctx context.Context, entry domain.ActionHistory) (*domain.ActionHistory, error)
	ListByPOID(ctx context.Context, poID string) ([]domain.ActionHistory, error)
}

// TxRepos holds repositories bound to the active database transaction.
type TxRepos struct {
	Users         UserRepository
	RefreshTokens RefreshTokenRepository
	POs           PORepository
	History       HistoryRepository
}

// TxRunner runs business operations atomically inside an ACID transaction.
type TxRunner interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context, repos TxRepos) error) error
}
