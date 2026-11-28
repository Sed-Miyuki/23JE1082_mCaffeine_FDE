package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/pdf"
)

const MaxPDFSizeBytes = 5 * 1024 * 1024 // 5 MB

// POInput holds editable fields for creating or updating a Purchase Order.
type POInput struct {
	PONumber           *string           `json:"po_number"`
	PODate             *string           `json:"po_date"`
	VendorName         *string           `json:"vendor_name"`
	DocumentTotalPaise *int64            `json:"document_total_paise"`
	ExtractionMethod   string            `json:"extraction_method"`
	ExtractionWarning  string            `json:"extraction_warning"`
	PDFStorageKey      string            `json:"pdf_storage_key"`
	PDFFilename        string            `json:"pdf_filename"`
	LineItems          []domain.LineItem `json:"line_items"`
}

// POService implements PO lifecycle, RBAC/ownership checks, and transactional audit logging.
type POService struct {
	pos     PORepository
	history HistoryRepository
	tx      TxRunner
	storage ObjectStorage
	logger  *slog.Logger
}

// NewPOService constructs a POService.
func NewPOService(pos PORepository, history HistoryRepository, tx TxRunner, storage ObjectStorage, logger *slog.Logger) *POService {
	return &POService{
		pos:     pos,
		history: history,
		tx:      tx,
		storage: storage,
		logger:  logger,
	}
}

// CreatePO creates a new DRAFT PO (manual or extracted) and appends a CREATED history entry atomically.
func (s *POService) CreatePO(ctx context.Context, user domain.AuthUser, input POInput) (*domain.PurchaseOrder, error) {
	if !user.IsCreator {
		return nil, domain.ErrForbidden
	}

	method := domain.ExtractionMethod(strings.TrimSpace(input.ExtractionMethod))
	if method == "" {
		method = domain.ExtractionManual
	}

	storageKey := strings.TrimSpace(input.PDFStorageKey)
	if storageKey == "" {
		storageKey = "manual-entry"
	}
	filename := strings.TrimSpace(input.PDFFilename)
	if filename == "" {
		filename = "manual-entry"
	}

	po := &domain.PurchaseOrder{
		PONumber:          trimPtr(input.PONumber),
		PODate:            trimPtr(input.PODate),
		VendorName:        trimPtr(input.VendorName),
		DocumentTotalPaise: input.DocumentTotalPaise,
		Status:            domain.StatusDraft,
		ExtractionMethod:  method,
		ExtractionWarning: strings.TrimSpace(input.ExtractionWarning),
		PDFStorageKey:     storageKey,
		PDFFilename:       filename,
		CreatedBy:         user.ID,
		CreatedByUsername: user.Username,
		LineItems:         input.LineItems,
	}

	checks := EvaluatePOChecks(po)
	po.CalculatedTotalPaise = checks.CalculatedTotalPaise
	po.TotalsMatch = checks.TotalsMatch
	if len(po.LineItems) == 0 && po.ExtractionWarning == "" {
		po.ExtractionWarning = "Line items not checked"
	}

	var created *domain.PurchaseOrder
	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		if po.PONumber != nil {
			dup, err := repos.POs.ExistsPONumber(txCtx, *po.PONumber, "")
			if err != nil {
				return err
			}
			if dup {
				return domain.ErrDuplicatePO
			}
		}

		var err error
		created, err = repos.POs.Create(txCtx, po)
		if err != nil {
			return err
		}

		if err := repos.POs.ReplaceLineItems(txCtx, created.ID, po.LineItems); err != nil {
			return err
		}
		created.LineItems = po.LineItems

		entry, err := repos.History.Append(txCtx, domain.ActionHistory{
			POID:          created.ID,
			ActorID:       user.ID,
			ActorUsername: user.Username,
			Action:        domain.ActionCreated,
			FromStatus:    nil,
			ToStatus:      domain.StatusDraft,
			Remark:        fmt.Sprintf("Created via %s", created.ExtractionMethod),
		})
		if err != nil {
			return err
		}
		created.ActionHistory = []domain.ActionHistory{*entry}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.enrichPOView(ctx, user, created, checks)
	return created, nil
}

// UploadPDFAndCreatePO extracts fields from a digital PDF (or flags scans/garbled PDFs for manual entry),
// stores the original PDF in object storage, and creates a DRAFT PO inside an ACID transaction.
func (s *POService) UploadPDFAndCreatePO(ctx context.Context, user domain.AuthUser, filename string, data []byte) (*domain.PurchaseOrder, error) {
	if !user.IsCreator {
		return nil, domain.ErrForbidden
	}
	if len(data) == 0 || len(data) > MaxPDFSizeBytes {
		return nil, fmt.Errorf("%w: PDF must be between 1 byte and 5 MB", domain.ErrBadRequest)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: uploaded file is not a valid PDF", domain.ErrBadRequest)
	}
	if s.storage == nil || !s.storage.IsConfigured() {
		return nil, fmt.Errorf("object storage is not configured")
	}

	text, err := pdf.ExtractLayoutText(ctx, data)
	var parsed pdf.ParsedPO
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("pdf_text_extraction_failed", "filename", sanitizePDFFilename(filename), "error", err.Error())
		}
		parsed = pdf.ParsedPO{
			ExtractionMethod:  domain.ExtractionManual,
			ExtractionWarning: "Could not read text layer from PDF. Please enter the PO details manually.",
			LineItems:         []domain.LineItem{},
		}
	} else if readable, reason := pdf.CheckReadability(text); !readable {
		parsed = pdf.ParsedPO{
			ExtractionMethod:  domain.ExtractionManual,
			ExtractionWarning: reason,
			LineItems:         []domain.LineItem{},
		}
	} else {
		parsed = pdf.ParseDigitalPOText(text)
	}

	// Stop duplicate POs before uploading a redundant file to object storage
	if parsed.PONumber != nil {
		dup, dupErr := s.pos.ExistsPONumber(ctx, *parsed.PONumber, "")
		if dupErr != nil {
			return nil, dupErr
		}
		if dup {
			return nil, domain.ErrDuplicatePO
		}
	}

	safeName := sanitizePDFFilename(filename)
	storageKey := fmt.Sprintf("pos/%s/uploads/%s.pdf", user.ID, randomHexString(10))
	if err := s.storage.UploadPDF(ctx, storageKey, data, "application/pdf"); err != nil {
		return nil, fmt.Errorf("upload pdf to object storage: %w", err)
	}

	return s.CreatePO(ctx, user, POInput{
		PONumber:           parsed.PONumber,
		PODate:             parsed.PODate,
		VendorName:         parsed.VendorName,
		DocumentTotalPaise: parsed.DocumentTotalPaise,
		ExtractionMethod:   string(parsed.ExtractionMethod),
		ExtractionWarning:  parsed.ExtractionWarning,
		PDFStorageKey:      storageKey,
		PDFFilename:        safeName,
		LineItems:          parsed.LineItems,
	})
}

// ListPOs lists POs visible to user based on role and optional scope ("my", "queue", or "").
func (s *POService) ListPOs(ctx context.Context, user domain.AuthUser, scope string) ([]domain.PurchaseOrder, error) {
	pos, err := s.pos.ListVisible(ctx, user, scope)
	if err != nil {
		return nil, err
	}
	for i := range pos {
		applyCapabilities(user, &pos[i])
	}
	return pos, nil
}

// GetPO returns a PO with line items, validation status, and append-only action history if user is authorized to view it.
func (s *POService) GetPO(ctx context.Context, user domain.AuthUser, poID string) (*domain.PurchaseOrder, error) {
	po, err := s.pos.GetByID(ctx, poID)
	if err != nil {
		return nil, err
	}

	if !canViewPO(user, po) {
		return nil, domain.ErrNotFound
	}

	history, err := s.history.ListByPOID(ctx, po.ID)
	if err != nil {
		return nil, err
	}
	po.ActionHistory = history

	checks := EvaluatePOChecks(po)
	s.enrichPOView(ctx, user, po, checks)
	return po, nil
}

// UpdatePO updates a DRAFT or REJECTED PO owned by the current Creator.
func (s *POService) UpdatePO(ctx context.Context, user domain.AuthUser, poID string, input POInput) (*domain.PurchaseOrder, error) {
	if !user.IsCreator {
		return nil, domain.ErrForbidden
	}

	var updated *domain.PurchaseOrder
	var checks CheckResult

	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		existing, err := repos.POs.GetByIDForUpdate(txCtx, poID)
		if err != nil {
			return err
		}

		// Anti-enumeration: another creator's PO is treated as not found
		if existing.CreatedBy != user.ID {
			return domain.ErrNotFound
		}

		if existing.Status != domain.StatusDraft && existing.Status != domain.StatusRejected {
			return domain.ErrConflict
		}

		existing.PONumber = trimPtr(input.PONumber)
		existing.PODate = trimPtr(input.PODate)
		existing.VendorName = trimPtr(input.VendorName)
		existing.DocumentTotalPaise = input.DocumentTotalPaise
		existing.LineItems = input.LineItems

		checks = EvaluatePOChecks(existing)
		existing.CalculatedTotalPaise = checks.CalculatedTotalPaise
		existing.TotalsMatch = checks.TotalsMatch
		if len(existing.LineItems) == 0 {
			existing.ExtractionWarning = "Line items not checked"
		} else {
			existing.ExtractionWarning = ""
		}

		if existing.PONumber != nil {
			dup, err := repos.POs.ExistsPONumber(txCtx, *existing.PONumber, existing.ID)
			if err != nil {
				return err
			}
			if dup {
				return domain.ErrDuplicatePO
			}
		}

		updated, err = repos.POs.Update(txCtx, existing)
		if err != nil {
			return err
		}
		if err := repos.POs.ReplaceLineItems(txCtx, updated.ID, existing.LineItems); err != nil {
			return err
		}
		updated.LineItems = existing.LineItems

		hist, err := repos.History.ListByPOID(txCtx, updated.ID)
		if err != nil {
			return err
		}
		updated.ActionHistory = hist
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.enrichPOView(ctx, user, updated, checks)
	return updated, nil
}

// SubmitPO runs all server-side checks and atomically transitions a DRAFT/REJECTED PO to SUBMITTED.
func (s *POService) SubmitPO(ctx context.Context, user domain.AuthUser, poID string) (*domain.PurchaseOrder, error) {
	if !user.IsCreator {
		return nil, domain.ErrForbidden
	}

	var result *domain.PurchaseOrder
	var checks CheckResult

	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		po, err := repos.POs.GetByIDForUpdate(txCtx, poID)
		if err != nil {
			return err
		}
		if po.CreatedBy != user.ID {
			return domain.ErrNotFound
		}
		if po.Status != domain.StatusDraft && po.Status != domain.StatusRejected {
			return domain.ErrConflict
		}

		checks = EvaluatePOChecks(po)
		if len(checks.Errors) > 0 {
			return &domain.ValidationError{Issues: checks.Errors}
		}

		if po.PONumber != nil {
			dup, err := repos.POs.ExistsPONumber(txCtx, *po.PONumber, po.ID)
			if err != nil {
				return err
			}
			if dup {
				return domain.ErrDuplicatePO
			}
		}

		warning := po.ExtractionWarning
		if len(po.LineItems) == 0 {
			warning = "Line items not checked"
		} else {
			warning = ""
		}

		ok, err := repos.POs.TransitionToSubmitted(txCtx, po.ID, user.ID, checks.TotalsMatch, checks.CalculatedTotalPaise, warning)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConflict
		}

		from := string(po.Status)
		action := domain.ActionSubmitted
		if po.Status == domain.StatusRejected {
			action = domain.ActionResubmitted
		}

		if _, err := repos.History.Append(txCtx, domain.ActionHistory{
			POID:          po.ID,
			ActorID:       user.ID,
			ActorUsername: user.Username,
			Action:        action,
			FromStatus:    &from,
			ToStatus:      domain.StatusSubmitted,
			Remark:        "",
		}); err != nil {
			return err
		}

		po.Status = domain.StatusSubmitted
		po.TotalsMatch = checks.TotalsMatch
		po.CalculatedTotalPaise = checks.CalculatedTotalPaise
		po.ExtractionWarning = warning
		po.ActionHistory, err = repos.History.ListByPOID(txCtx, po.ID)
		if err != nil {
			return err
		}
		result = po
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.enrichPOView(ctx, user, result, checks)
	return result, nil
}

// ApprovePO atomically approves a SUBMITTED PO if the actor is an Approver and NOT the creator.
func (s *POService) ApprovePO(ctx context.Context, user domain.AuthUser, poID, remark string) (*domain.PurchaseOrder, error) {
	return s.decidePO(ctx, user, poID, domain.StatusApproved, strings.TrimSpace(remark))
}

// RejectPO atomically rejects a SUBMITTED PO with a mandatory non-empty reason if the actor is an Approver and NOT the creator.
func (s *POService) RejectPO(ctx context.Context, user domain.AuthUser, poID, reason string) (*domain.PurchaseOrder, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: rejection reason is required", domain.ErrBadRequest)
	}
	return s.decidePO(ctx, user, poID, domain.StatusRejected, trimmed)
}

func (s *POService) decidePO(ctx context.Context, user domain.AuthUser, poID string, targetStatus domain.POStatus, remark string) (*domain.PurchaseOrder, error) {
	if !user.IsApprover {
		return nil, domain.ErrForbidden
	}

	var result *domain.PurchaseOrder

	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		updated, err := repos.POs.TransitionDecision(txCtx, poID, user.ID, targetStatus)
		if err != nil {
			return err
		}

		if !updated {
			existing, getErr := repos.POs.GetByIDForUpdate(txCtx, poID)
			if getErr != nil {
				return getErr
			}
			// Rule 3: Nobody can approve or reject a PO they created, whatever their roles
			if existing.CreatedBy == user.ID {
				return domain.ErrForbidden
			}
			// Rule 5: Only SUBMITTED POs can be approved/rejected
			return domain.ErrConflict
		}

		from := string(domain.StatusSubmitted)
		action := domain.ActionApproved
		if targetStatus == domain.StatusRejected {
			action = domain.ActionRejected
		}

		if _, err := repos.History.Append(txCtx, domain.ActionHistory{
			POID:          poID,
			ActorID:       user.ID,
			ActorUsername: user.Username,
			Action:        action,
			FromStatus:    &from,
			ToStatus:      targetStatus,
			Remark:        remark,
		}); err != nil {
			return err
		}

		po, err := repos.POs.GetByID(txCtx, poID)
		if err != nil {
			return err
		}
		po.ActionHistory, err = repos.History.ListByPOID(txCtx, poID)
		if err != nil {
			return err
		}
		result = po
		return nil
	})
	if err != nil {
		return nil, err
	}

	checks := EvaluatePOChecks(result)
	s.enrichPOView(ctx, user, result, checks)
	return result, nil
}

// AttachPDF validates and uploads a PDF (<= 5 MB, %PDF- header) to Supabase Storage for a DRAFT/REJECTED PO.
func (s *POService) AttachPDF(ctx context.Context, user domain.AuthUser, poID, filename string, data []byte) (*domain.PurchaseOrder, error) {
	if !user.IsCreator {
		return nil, domain.ErrForbidden
	}
	if len(data) == 0 || len(data) > MaxPDFSizeBytes {
		return nil, fmt.Errorf("%w: PDF must be between 1 byte and 5 MB", domain.ErrBadRequest)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: uploaded file is not a valid PDF", domain.ErrBadRequest)
	}
	if s.storage == nil || !s.storage.IsConfigured() {
		return nil, fmt.Errorf("object storage is not configured")
	}

	existing, err := s.pos.GetByID(ctx, poID)
	if err != nil {
		return nil, err
	}
	if existing.CreatedBy != user.ID {
		return nil, domain.ErrNotFound
	}
	if existing.Status != domain.StatusDraft && existing.Status != domain.StatusRejected {
		return nil, domain.ErrConflict
	}

	safeName := sanitizePDFFilename(filename)
	storageKey := fmt.Sprintf("pos/%s/%s/%s.pdf", user.ID, poID, randomHexString(8))
	if err := s.storage.UploadPDF(ctx, storageKey, data, "application/pdf"); err != nil {
		return nil, fmt.Errorf("upload pdf to object storage: %w", err)
	}

	var updated *domain.PurchaseOrder
	err = s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		locked, getErr := repos.POs.GetByIDForUpdate(txCtx, poID)
		if getErr != nil {
			return getErr
		}
		if locked.CreatedBy != user.ID {
			return domain.ErrNotFound
		}
		if locked.Status != domain.StatusDraft && locked.Status != domain.StatusRejected {
			return domain.ErrConflict
		}
		if err := repos.POs.UpdatePDF(txCtx, poID, storageKey, safeName); err != nil {
			return err
		}
		locked, err = repos.POs.GetByID(txCtx, poID)
		if err != nil {
			return err
		}
		locked.ActionHistory, err = repos.History.ListByPOID(txCtx, poID)
		if err != nil {
			return err
		}
		updated = locked
		return nil
	})
	if err != nil {
		return nil, err
	}

	checks := EvaluatePOChecks(updated)
	s.enrichPOView(ctx, user, updated, checks)
	return updated, nil
}

// DeleteDraftPO deletes a DRAFT PO owned by the Creator (never SUBMITTED, REJECTED, or APPROVED POs).
func (s *POService) DeleteDraftPO(ctx context.Context, user domain.AuthUser, poID string) error {
	if !user.IsCreator {
		return domain.ErrForbidden
	}

	var storageKey string
	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		existing, err := repos.POs.GetByIDForUpdate(txCtx, poID)
		if err != nil {
			return err
		}
		if existing.CreatedBy != user.ID {
			return domain.ErrNotFound
		}
		if existing.Status != domain.StatusDraft {
			return domain.ErrConflict
		}
		deleted, err := repos.POs.DeleteDraft(txCtx, poID, user.ID)
		if err != nil {
			return err
		}
		if !deleted {
			return domain.ErrConflict
		}
		storageKey = existing.PDFStorageKey
		return nil
	})
	if err != nil {
		return err
	}

	if storageKey != "" && storageKey != "manual-entry" && s.storage != nil && s.storage.IsConfigured() {
		if delErr := s.storage.DeletePDF(ctx, storageKey); delErr != nil && s.logger != nil {
			s.logger.Warn("pdf_delete_cleanup_failed", "po_id", poID, "error", delErr.Error())
		}
	}
	return nil
}

// ResetAllDemoData wipes all POs, line items, action history, and stored PDFs when ALLOW_DEMO_RESET=true.
// Keeps provisioned user accounts and active sessions intact.
func (s *POService) ResetAllDemoData(ctx context.Context, user domain.AuthUser, allowReset bool) (int, error) {
	if !allowReset || !user.IsApprover {
		return 0, domain.ErrForbidden
	}

	var keys []string
	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		var err error
		keys, err = repos.POs.ResetAllData(txCtx)
		return err
	})
	if err != nil {
		return 0, err
	}

	deletedObjects := 0
	if s.storage != nil && s.storage.IsConfigured() {
		for _, k := range keys {
			if delErr := s.storage.DeletePDF(ctx, k); delErr != nil {
				if s.logger != nil {
					s.logger.Warn("reset_storage_delete_failed", "key", k, "error", delErr.Error())
				}
			} else {
				deletedObjects++
			}
		}
	}
	if s.logger != nil {
		s.logger.Warn("demo_data_reset_executed", "actor", user.Username, "deleted_objects", deletedObjects)
	}
	return deletedObjects, nil
}

func (s *POService) enrichPOView(ctx context.Context, user domain.AuthUser, po *domain.PurchaseOrder, checks CheckResult) {
	po.ValidationErrors = checks.Errors
	po.ValidationWarnings = checks.Warnings

	// Also surface duplicate warning on DRAFT view so creators know early before clicking Submit
	if po.Status == domain.StatusDraft && po.PONumber != nil && strings.TrimSpace(*po.PONumber) != "" {
		if dup, err := s.pos.ExistsPONumber(ctx, *po.PONumber, po.ID); err == nil && dup {
			po.ValidationErrors = append(po.ValidationErrors, domain.ValidationIssue{
				Field:   "po_number",
				Message: "A PO with this number already exists",
			})
		}
	}

	if po.PDFStorageKey != "" && po.PDFStorageKey != "manual-entry" && s.storage != nil && s.storage.IsConfigured() {
		if signedURL, err := s.storage.CreateSignedURL(ctx, po.PDFStorageKey, 300); err == nil {
			po.PDFSignedURL = signedURL
		} else if s.logger != nil {
			s.logger.Warn("pdf_signed_url_failed", "po_id", po.ID, "error", err.Error())
		}
	}

	applyCapabilities(user, po)
}

func sanitizePDFFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" {
		return "document.pdf"
	}
	return base
}

func randomHexString(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "file"
	}
	return hex.EncodeToString(b)
}

func canViewPO(user domain.AuthUser, po *domain.PurchaseOrder) bool {
	if po.CreatedBy == user.ID && user.IsCreator {
		return true
	}
	if user.IsApprover && po.Status != domain.StatusDraft {
		return true
	}
	return false
}

func applyCapabilities(user domain.AuthUser, po *domain.PurchaseOrder) {
	isOwner := user.IsCreator && po.CreatedBy == user.ID
	editableStatus := po.Status == domain.StatusDraft || po.Status == domain.StatusRejected
	po.CanEdit = isOwner && editableStatus
	po.CanSubmit = isOwner && editableStatus
	canDecide := user.IsApprover && po.CreatedBy != user.ID && po.Status == domain.StatusSubmitted
	po.CanApprove = canDecide
	po.CanReject = canDecide
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// IsValidationErr extracts *domain.ValidationError if present.
func IsValidationErr(err error) (*domain.ValidationError, bool) {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		return ve, true
	}
	return nil, false
}
