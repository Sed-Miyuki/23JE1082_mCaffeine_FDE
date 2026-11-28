package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/service"
)

const (
	SessionCookieName         = "pep_session"
	authUserCtxKey     ctxKey = "auth_user"
)

// RequireAuth verifies the signed session cookie (or Bearer token) and returns 401 if missing or invalid.
func RequireAuth(authSvc *service.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractToken(r)
			if token == "" {
				writeAuthError(w, http.StatusUnauthorized, "authentication required")
				return
			}

			user, err := authSvc.VerifySessionToken(token)
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized, "invalid or expired session")
				return
			}

			ctx := context.WithValue(r.Context(), authUserCtxKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireCreator rejects requests from users without the Creator role with 403 Forbidden.
func RequireCreator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetAuthUser(r.Context())
		if !ok {
			writeAuthError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if !user.IsCreator {
			writeAuthError(w, http.StatusForbidden, "creator role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireApprover rejects requests from users without the Approver role with 403 Forbidden.
func RequireApprover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetAuthUser(r.Context())
		if !ok {
			writeAuthError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if !user.IsApprover {
			writeAuthError(w, http.StatusForbidden, "approver role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GetAuthUser extracts the authenticated user from context.
func GetAuthUser(ctx context.Context) (domain.AuthUser, bool) {
	u, ok := ctx.Value(authUserCtxKey).(domain.AuthUser)
	return u, ok
}

func extractToken(r *http.Request) string {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		return strings.TrimSpace(cookie.Value)
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	return ""
}

func writeAuthError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
