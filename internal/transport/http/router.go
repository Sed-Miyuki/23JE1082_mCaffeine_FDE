package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pep-po-tool/internal/transport/http/handler"
	"pep-po-tool/internal/transport/http/middleware"
)

// NewRouter builds the root chi HTTP router with observability middlewares and routes.
func NewRouter(logger *slog.Logger, healthHandler *handler.HealthHandler) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer(logger))
	r.Use(middleware.StructuredLogger(logger))

	r.Get("/health", healthHandler.Health)
	r.Get("/api/health", healthHandler.Health)
	r.Get("/", healthHandler.Root)

	return r
}
