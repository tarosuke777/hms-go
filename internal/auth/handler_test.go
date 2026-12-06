package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

type authenticatorFunc func(*http.Request, string, string) (string, error)

func (f authenticatorFunc) Authenticate(r *http.Request, username, password string) (string, error) {
	return f(r, username, password)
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
	handler := NewHandler(authenticatorFunc(func(_ *http.Request, username, password string) (string, error) {
		if username != "input-user" || password != "secret" {
			t.Fatalf("Authenticate got (%q, %q)", username, password)
		}
		return "canonical-user", nil
	}), issuer)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(
		`{"username":"input-user","password":"secret"}`,
	))
	response := httptest.NewRecorder()
	mux := http.NewServeMux()
	RegisterRoutes(mux, handler)

	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	if got, want := strings.TrimSpace(response.Body.String()),
		`{"accessToken":"access-token","refreshToken":"refresh-token"}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
	if issuer.username != "canonical-user" {
		t.Fatalf("issuer username = %q, want canonical-user", issuer.username)
	}
}

func TestLoginRouteOnlyAcceptsPost(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(authenticatorFunc(func(_ *http.Request, _, _ string) (string, error) {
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
	handler := NewHandler(authenticatorFunc(func(_ *http.Request, _, _ string) (string, error) {
		return "", ErrInvalidCredentials
	}), &tokenIssuerStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(
		`{"username":"user","password":"wrong"}`,
	))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestLoginRejectsMalformedRequest(t *testing.T) {
	handler := NewHandler(authenticatorFunc(func(_ *http.Request, _, _ string) (string, error) {
		t.Fatal("Authenticate should not be called for malformed JSON")
		return "", nil
	}), &tokenIssuerStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":`))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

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

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

type userRepositoryFunc func(context.Context, string) (User, error)

func (f userRepositoryFunc) FindByName(ctx context.Context, name string) (User, error) {
	return f(ctx, name)
}

func TestDatabaseAuthenticatorChecksBCryptCredentials(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	authenticator := NewDatabaseAuthenticator(userRepositoryFunc(func(_ context.Context, name string) (User, error) {
		if name != "alice" {
			t.Fatalf("name = %q, want alice", name)
		}
		return User{Name: "alice", PasswordHash: "{bcrypt}" + string(hash), Role: 2}, nil
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)

	got, err := authenticator.Authenticate(request, "alice", "correct-password")

	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if got != "alice" {
		t.Fatalf("username = %q, want alice", got)
	}
}

func TestDatabaseAuthenticatorRejectsWrongPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	authenticator := NewDatabaseAuthenticator(userRepositoryFunc(func(context.Context, string) (User, error) {
		return User{Name: "alice", PasswordHash: "{bcrypt}" + string(hash), Role: 1}, nil
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)

	_, err = authenticator.Authenticate(request, "alice", "wrong-password")

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Authenticate() error = %v, want ErrInvalidCredentials", err)
	}
}
