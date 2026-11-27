package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pep-po-tool/internal/db"
	"pep-po-tool/internal/transport/http/middleware"
)

// HealthHandler serves health and readiness endpoints.
type HealthHandler struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(pool *pgxpool.Pool, logger *slog.Logger) *HealthHandler {
	return &HealthHandler{pool: pool, logger: logger}
}

// Health verifies that both the HTTP server and PostgreSQL database are reachable.
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC().Format(time.RFC3339)
	w.Header().Set("Content-Type", "application/json")

	if err := db.HealthCheck(r.Context(), h.pool); err != nil {
		h.logger.Error("health_check_failed",
			"request_id", middleware.GetRequestID(r.Context()),
			"error", err.Error(),
		)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":    "error",
			"db":        "unreachable",
			"timestamp": now,
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":    "ok",
		"db":        "connected",
		"timestamp": now,
	})
}

// Root serves a basic landing response for Milestone 1 smoke checks before the full UI is attached.
func (h *HealthHandler) Root(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"service": "pep-po-tool",
		"status":  "running",
	})
}
