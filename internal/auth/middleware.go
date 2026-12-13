package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

var ErrInvalidToken = errors.New("invalid access token")

type Principal struct {
	ID       int
	Username string
	Role     int
}

type PrincipalRepository interface {
	FindPrincipalByName(ctx context.Context, name string) (Principal, error)
}

type principalContextKey struct{}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func (i *JWTTokenIssuer) RequireAdmin(users PrincipalRepository) func(http.Handler) http.Handler {
	return i.requirePrincipal(users, []string{"/api/users"}, RoleAdmin)
}

func (i *JWTTokenIssuer) RequireAuthenticated(users PrincipalRepository, pathPrefixes ...string) func(http.Handler) http.Handler {
	return i.requirePrincipal(users, pathPrefixes, 0)
}

func (i *JWTTokenIssuer) requirePrincipal(users PrincipalRepository, pathPrefixes []string, requiredRole int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isPathWithinPrefixes(r.URL.Path, pathPrefixes) {
				next.ServeHTTP(w, r)
				return
			}
			if i == nil || users == nil {
				writeAuthorizationError(w, http.StatusServiceUnavailable, "authorization is not configured")
				return
			}

			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeAuthorizationError(w, http.StatusUnauthorized, "valid access token required")
				return
			}
			username, err := i.ParseAccessToken(parts[1])
			if err != nil {
				writeAuthorizationError(w, http.StatusUnauthorized, "valid access token required")
				return
			}

			principal, err := users.FindPrincipalByName(r.Context(), username)
			if errors.Is(err, ErrUserNotFound) {
				writeAuthorizationError(w, http.StatusUnauthorized, "valid access token required")
				return
			}
			if err != nil {
				slog.Error("load authenticated user", "err", err)
				writeAuthorizationError(w, http.StatusInternalServerError, "authentication failed")
				return
			}
			if principal.Role != RoleAdmin && principal.Role != RoleGeneral {
				writeAuthorizationError(w, http.StatusForbidden, "unsupported user role")
				return
			}
			if requiredRole != 0 && principal.Role != requiredRole {
				writeAuthorizationError(w, http.StatusForbidden, "insufficient permissions")
				return
			}

			ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isPathWithinPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func isPathWithinPrefixes(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if isPathWithinPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func writeAuthorizationError(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(huma.ErrorModel{
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	}); err != nil {
		slog.Error("write authorization error", "err", err)
	}
}
