package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type principalRepositoryFunc func(context.Context, string) (Principal, error)

func (f principalRepositoryFunc) FindPrincipalByName(ctx context.Context, name string) (Principal, error) {
	return f(ctx, name)
}

func TestRequireAdminAuthenticatesOnlyAdminAccessTokens(t *testing.T) {
	issuer, err := NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	users := principalRepositoryFunc(func(_ context.Context, name string) (Principal, error) {
		switch name {
		case "admin":
			return Principal{ID: 10, Username: name, Role: RoleAdmin}, nil
		case "general":
			return Principal{ID: 20, Username: name, Role: RoleGeneral}, nil
		case "unsupported":
			return Principal{ID: 30, Username: name, Role: 0}, nil
		default:
			return Principal{}, ErrUserNotFound
		}
	})
	handler := issuer.RequireAdmin(users)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPathWithinPrefix(r.URL.Path, "/api/users") {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				t.Error("principal was not added to request context")
			}
			if principal.ID != 10 || principal.Username != "admin" {
				t.Errorf("principal = %+v, want admin principal", principal)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	accessToken, err := issuer.GenerateAccessToken("admin")
	if err != nil {
		t.Fatal(err)
	}
	generalToken, err := issuer.GenerateAccessToken("general")
	if err != nil {
		t.Fatal(err)
	}
	unsupportedRoleToken, err := issuer.GenerateAccessToken("unsupported")
	if err != nil {
		t.Fatal(err)
	}
	refreshToken, err := issuer.GenerateRefreshToken("admin")
	if err != nil {
		t.Fatal(err)
	}
	otherIssuer, err := NewJWTTokenIssuer("a-different-secret-with-at-least-32-bytes", time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	invalidSignatureToken, err := otherIssuer.GenerateAccessToken("admin")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		path       string
		token      string
		wantStatus int
	}{
		{name: "admin access", path: "/api/users", token: accessToken, wantStatus: http.StatusNoContent},
		{name: "general access", path: "/api/users", token: generalToken, wantStatus: http.StatusForbidden},
		{name: "unsupported role", path: "/api/users", token: unsupportedRoleToken, wantStatus: http.StatusForbidden},
		{name: "refresh token", path: "/api/users", token: refreshToken, wantStatus: http.StatusUnauthorized},
		{name: "invalid signature", path: "/api/users", token: invalidSignatureToken, wantStatus: http.StatusUnauthorized},
		{name: "missing token", path: "/api/users", wantStatus: http.StatusUnauthorized},
		{name: "public route", path: "/healthz", wantStatus: http.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.token != "" {
				request.Header.Set("Authorization", "Bearer "+test.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body)
			}
		})
	}
}

func TestRequireAuthenticatedSupportsMultiplePathPrefixes(t *testing.T) {
	issuer, err := NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	users := principalRepositoryFunc(func(_ context.Context, name string) (Principal, error) {
		return Principal{ID: 42, Username: name, Role: RoleGeneral}, nil
	})
	handler := issuer.RequireAuthenticated(users,
		"/api/artists",
		"/api/music",
		"/api/authors",
		"/api/books",
		"/api/training-menus",
		"/api/trainings",
		"/api/target-areas",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	)
	token, err := issuer.GenerateAccessToken("general")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/artists",
		"/api/music",
		"/api/authors",
		"/api/books",
		"/api/training-menus",
		"/api/trainings",
		"/api/target-areas",
	} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusNoContent, response.Body)
			}
		})
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/books", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing-token status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestParseAccessTokenAcceptsLegacyAccessButRejectsLegacyRefreshToken(t *testing.T) {
	issuer, err := NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	legacyAccess, err := issuer.generate("admin", time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	legacyRefresh, err := issuer.generate("admin", 24*time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}

	if username, err := issuer.ParseAccessToken(legacyAccess); err != nil || username != "admin" {
		t.Fatalf("legacy access token = (%q, %v), want (admin, nil)", username, err)
	}
	if _, err := issuer.ParseAccessToken(legacyRefresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("legacy refresh token error = %v, want ErrInvalidToken", err)
	}
}
