package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"pep-po-tool/internal/service"
	"pep-po-tool/internal/transport/http/middleware"
)

// AuthHandler handles login, token refresh, logout, and current-user endpoints.
type AuthHandler struct {
	authSvc        *service.AuthService
	cookieSecure   bool
	allowDemoReset bool
	logger         *slog.Logger
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(authSvc *service.AuthService, cookieSecure, allowDemoReset bool, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		authSvc:        authSvc,
		cookieSecure:   cookieSecure,
		allowDemoReset: allowDemoReset,
		logger:         logger,
	}
}

type loginRequest struct {
	Login    string `json:"login"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Login authenticates credentials and issues an Access JWT + DB-stored Refresh Token.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req, false); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	login := strings.TrimSpace(req.Login)
	if login == "" {
		login = strings.TrimSpace(req.Username)
	}
	if login == "" {
		login = strings.TrimSpace(req.Email)
	}

	pair, err := h.authSvc.Login(r.Context(), login, req.Password)
	if err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	h.setTokenCookies(w, pair)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":          pair.User,
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"allow_reset":   h.allowDemoReset,
	})
}

// Refresh rotates a valid DB-backed refresh token and issues a fresh Access JWT + Refresh Token.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	rawRefresh := extractRefreshToken(r)
	if rawRefresh == "" {
		var req refreshRequest
		if err := decodeJSON(r, &req, true); err != nil {
			handleServiceError(w, r, h.logger, err)
			return
		}
		rawRefresh = strings.TrimSpace(req.RefreshToken)
	}

	pair, err := h.authSvc.Refresh(r.Context(), rawRefresh)
	if err != nil {
		h.clearTokenCookies(w)
		handleServiceError(w, r, h.logger, err)
		return
	}

	h.setTokenCookies(w, pair)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":          pair.User,
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"allow_reset":   h.allowDemoReset,
	})
}

// Logout revokes the current refresh token in the database and clears auth cookies.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	rawRefresh := extractRefreshToken(r)
	if rawRefresh == "" {
		var req refreshRequest
		_ = decodeJSON(r, &req, true)
		rawRefresh = strings.TrimSpace(req.RefreshToken)
	}

	if err := h.authSvc.Logout(r.Context(), rawRefresh); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	h.clearTokenCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// LogoutAll revokes all refresh tokens for the authenticated user across all sessions.
func (h *AuthHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetAuthUser(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	if err := h.authSvc.LogoutAll(r.Context(), user.ID); err != nil {
		handleServiceError(w, r, h.logger, err)
		return
	}

	h.clearTokenCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "all_sessions_revoked"})
}

// Me returns the currently authenticated user.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetAuthUser(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        user,
		"allow_reset": h.allowDemoReset,
	})
}

func (h *AuthHandler) setTokenCookies(w http.ResponseWriter, pair *service.TokenPair) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.AccessCookieName,
		Value:    pair.AccessToken,
		Path:     "/",
		MaxAge:   int(h.authSvc.AccessTTL().Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.RefreshCookieName,
		Value:    pair.RefreshToken,
		Path:     "/api/auth",
		MaxAge:   int(h.authSvc.RefreshTTL().Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
}

func (h *AuthHandler) clearTokenCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.AccessCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.RefreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
}

func extractRefreshToken(r *http.Request) string {
	if cookie, err := r.Cookie(middleware.RefreshCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}
