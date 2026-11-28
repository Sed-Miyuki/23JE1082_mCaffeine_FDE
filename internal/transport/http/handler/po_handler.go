package handler

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/service"
	"pep-po-tool/internal/transport/http/middleware"
)

// POHandler exposes PO CRUD, submission, and approval/rejection HTTP endpoints.
type POHandler struct {
	poSvc          *service.POService
	allowDemoReset bool
	logger         *slog.Logger
}

// NewPOHandler constructs a POHandler.
func NewPOHandler(poSvc *service.POService, allowDemoReset bool, logger *slog.Logger) *POHandler {
	return &POHandler{poSvc: poSvc, allowDemoReset: allowDemoReset, logger: logger}
}

// List returns POs visible to the logged-in user.
func (h *POHandler) List(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	scope := r.URL.Query().Get("scope")

	pos, err := h.poSvc.ListPOs(r.Context(), user, scope)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_orders": pos})
}

// Get returns a single PO with line items, checks, and append-only action history.
func (h *POHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	po, err := h.poSvc.GetPO(r.Context(), user, poID)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

// Create creates a new DRAFT PO from manual form input.
func (h *POHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	var input service.POInput
	if err := decodeJSON(r, &input, false); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	po, err := h.poSvc.CreatePO(r.Context(), user, input)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"purchase_order": po})
}

// Update edits a DRAFT or REJECTED PO owned by the creator.
func (h *POHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	var input service.POInput
	if err := decodeJSON(r, &input, false); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	po, err := h.poSvc.UpdatePO(r.Context(), user, poID, input)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

// Submit runs server-side validation and submits a DRAFT/REJECTED PO for approval.
func (h *POHandler) Submit(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	po, err := h.poSvc.SubmitPO(r.Context(), user, poID)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

type approveRequest struct {
	Remark string `json:"remark"`
}

// Approve atomically approves a SUBMITTED PO (enforcing approver role and no self-approval).
func (h *POHandler) Approve(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	var req approveRequest
	if err := decodeJSON(r, &req, true); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	po, err := h.poSvc.ApprovePO(r.Context(), user, poID, req.Remark)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

type rejectRequest struct {
	Reason string `json:"reason"`
}

// Reject atomically rejects a SUBMITTED PO with a mandatory non-empty reason.
func (h *POHandler) Reject(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	var req rejectRequest
	if err := decodeJSON(r, &req, false); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	po, err := h.poSvc.RejectPO(r.Context(), user, poID, req.Reason)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

// AttachPDF uploads a PDF (<= 5 MB) to object storage and links it to a DRAFT/REJECTED PO.
func (h *POHandler) AttachPDF(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	r.Body = http.MaxBytesReader(w, r.Body, service.MaxPDFSizeBytes+1024*64)
	if err := r.ParseMultipartForm(service.MaxPDFSizeBytes + 1024*64); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "PDF file must be 5 MB or smaller"})
			return
		}
		handleServiceError(w, r, h.logger, domain.ErrBadRequest)
		return
	}

	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing 'file' field in multipart upload"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, service.MaxPDFSizeBytes+1))
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	if len(data) > service.MaxPDFSizeBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "PDF file must be 5 MB or smaller"})
		return
	}

	po, err := h.poSvc.AttachPDF(r.Context(), user, poID, hdr.Filename, data)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purchase_order": po})
}

// UploadPDF handles POST /api/pos/upload: extracts digital PO fields, saves PDF to object storage, and creates a DRAFT PO.
func (h *POHandler) UploadPDF(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, service.MaxPDFSizeBytes+1024*64)
	if err := r.ParseMultipartForm(service.MaxPDFSizeBytes + 1024*64); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "PDF file must be 5 MB or smaller"})
			return
		}
		handleServiceError(w, r, h.logger, domain.ErrBadRequest)
		return
	}

	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing 'file' field in multipart upload"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, service.MaxPDFSizeBytes+1))
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	if len(data) > service.MaxPDFSizeBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "PDF file must be 5 MB or smaller"})
		return
	}

	po, err := h.poSvc.UploadPDFAndCreatePO(r.Context(), user, hdr.Filename, data)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"purchase_order": po})
}

// Delete deletes a DRAFT PO owned by the current Creator.
func (h *POHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	poID := chi.URLParam(r, "id")

	if err := h.poSvc.DeleteDraftPO(r.Context(), user, poID); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ResetDemo wipes all POs, line items, action history, and stored PDFs when ALLOW_DEMO_RESET=true.
func (h *POHandler) ResetDemo(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetAuthUser(r.Context())
	deletedFiles, err := h.poSvc.ResetAllDemoData(r.Context(), user, h.allowDemoReset)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "reset_complete",
		"deleted_files": deletedFiles,
	})
}
