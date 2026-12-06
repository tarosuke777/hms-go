package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

type authenticatorFunc func(context.Context, string, string) (string, error)

func (f authenticatorFunc) Authenticate(ctx context.Context, username, password string) (string, error) {
	return f(ctx, username, password)
}

type tokenIssuerStub struct {
	username string
}

func (s *tokenIssuerStub) GenerateAccessToken(username string) (string, error) {
	s.username = username
	return "access-token", nil
}

func (s *tokenIssuerStub) GenerateRefreshToken(username string) (string, error) {
	if username != s.username {
		return "", errors.New("unexpected username")
	}
	return "refresh-token", nil
}

func TestLoginReturnsTokensForAuthenticatedUsername(t *testing.T) {
	issuer := &tokenIssuerStub{}
	handler := NewHandler(authenticatorFunc(func(_ context.Context, username, password string) (string, error) {
		if username != "input-user" || password != "secret" {
			t.Fatalf("Authenticate got (%q, %q)", username, password)
		}
		return "canonical-user", nil
	}), issuer)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(
		`{"username":"input-user","password":"secret"}`,
	))
	response := httptest.NewRecorder()
	mux := newTestMux(handler)

	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if body["accessToken"] != "access-token" || body["refreshToken"] != "refresh-token" {
		t.Fatalf("body = %v, want both tokens", body)
	}
	if issuer.username != "canonical-user" {
		t.Fatalf("issuer username = %q, want canonical-user", issuer.username)
	}
}

func TestLoginRouteOnlyAcceptsPost(t *testing.T) {
	mux := newTestMux(NewHandler(authenticatorFunc(func(context.Context, string, string) (string, error) {
		t.Fatal("Authenticate should not be called for GET")
		return "", nil
	}), &tokenIssuerStub{}))
	request := httptest.NewRequest(http.MethodGet, "/api/auth/login", nil)
	response := httptest.NewRecorder()

	mux.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}

func TestLoginRejectsInvalidCredentials(t *testing.T) {
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (string, error) {
		return "", ErrInvalidCredentials
	}), &tokenIssuerStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(
		`{"username":"user","password":"wrong"}`,
	))
	response := httptest.NewRecorder()

	newTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestLoginRejectsMalformedRequest(t *testing.T) {
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (string, error) {
		t.Fatal("Authenticate should not be called for malformed JSON")
		return "", nil
	}), &tokenIssuerStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":`))
	response := httptest.NewRecorder()

	newTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestLoginReturnsServiceUnavailableWithoutDependencies(t *testing.T) {
	handler := NewHandler(nil, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(
		`{"username":"user","password":"secret"}`,
	))
	response := httptest.NewRecorder()

	newTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func newTestMux(handler *Handler) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterRoutes(humago.New(mux, huma.DefaultConfig("Test API", "1.0.0")), handler)
	return mux
}
