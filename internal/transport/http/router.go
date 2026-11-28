package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pep-po-tool/internal/service"
	"pep-po-tool/internal/transport/http/handler"
	"pep-po-tool/internal/transport/http/middleware"
)

// NewRouter builds the root chi HTTP router with observability, JWT auth, RBAC middlewares, and embedded UI.
func NewRouter(
	logger *slog.Logger,
	authSvc *service.AuthService,
	healthHandler *handler.HealthHandler,
	authHandler *handler.AuthHandler,
	poHandler *handler.POHandler,
	uiHandler *handler.UIHandler,
) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer(logger))
	r.Use(middleware.StructuredLogger(logger))

	r.Get("/health", healthHandler.Health)
	r.Get("/api/health", healthHandler.Health)

	if uiHandler != nil {
		r.Get("/", uiHandler.Index)
		r.Handle("/static/*", uiHandler.Static())
	} else {
		r.Get("/", healthHandler.Root)
	}

	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", authHandler.Login)
		r.Post("/refresh", authHandler.Refresh)
		r.Post("/logout", authHandler.Logout)
		r.With(middleware.RequireAuth(authSvc)).Post("/logout-all", authHandler.LogoutAll)
		r.With(middleware.RequireAuth(authSvc)).Get("/me", authHandler.Me)
	})

	r.Route("/api/pos", func(r chi.Router) {
		r.Use(middleware.RequireAuth(authSvc))

		r.Get("/", poHandler.List)
		r.Get("/{id}", poHandler.Get)

		r.With(middleware.RequireCreator).Post("/", poHandler.Create)
		r.With(middleware.RequireCreator).Post("/upload", poHandler.UploadPDF)
		r.With(middleware.RequireCreator).Put("/{id}", poHandler.Update)
		r.With(middleware.RequireCreator).Delete("/{id}", poHandler.Delete)
		r.With(middleware.RequireCreator).Post("/{id}/pdf", poHandler.AttachPDF)
		r.With(middleware.RequireCreator).Post("/{id}/submit", poHandler.Submit)

		r.With(middleware.RequireApprover).Post("/{id}/approve", poHandler.Approve)
		r.With(middleware.RequireApprover).Post("/{id}/reject", poHandler.Reject)
	})

	r.With(middleware.RequireAuth(authSvc), middleware.RequireApprover).Post("/api/admin/reset", poHandler.ResetDemo)

	return r
}
