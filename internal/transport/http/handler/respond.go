package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/service"
	"pep-po-tool/internal/transport/http/middleware"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSON(r *http.Request, dst any, allowEmpty bool) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if errors.Is(err, io.EOF) && allowEmpty {
		return nil
	}
	if err != nil {
		return domain.ErrBadRequest
	}
	return nil
}

func handleServiceError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if ve, ok := service.IsValidationErr(err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "Validation failed. Please fix the highlighted fields.",
			"issues": ve.Issues,
		})
		return
	}

	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Invalid credentials or session expired"})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "You are not permitted to perform this action"})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Purchase order not found"})
	case errors.Is(err, domain.ErrDuplicatePO):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "A PO with this number already exists",
			"issues": []domain.ValidationIssue{
				{Field: "po_number", Message: "A PO with this number already exists"},
			},
		})
	case errors.Is(err, domain.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This action is not allowed for the current PO status"})
	case errors.Is(err, domain.ErrBadRequest):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		logger.Error("internal_server_error",
			"request_id", middleware.GetRequestID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"error", err.Error(),
		)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":      "An unexpected server error occurred. Please try again.",
			"request_id": middleware.GetRequestID(r.Context()),
		})
	}
}
