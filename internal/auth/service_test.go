package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func TestJWTTokenIssuerGeneratesTokensWithExpectedLifetimes(t *testing.T) {
	const secret = "local-test-secret-with-at-least-32-bytes"
	issuer, err := NewJWTTokenIssuer(secret, time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name string
		ttl  time.Duration
		make func(string) (string, error)
	}{
		{name: "access", ttl: time.Hour, make: issuer.GenerateAccessToken},
		{name: "refresh", ttl: 30 * 24 * time.Hour, make: issuer.GenerateRefreshToken},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := test.make("alice")
			if err != nil {
				t.Fatal(err)
			}
			claims := &jwt.RegisteredClaims{}
			token, err := jwt.ParseWithClaims(encoded, claims, func(token *jwt.Token) (any, error) {
				if token.Method != jwt.SigningMethodHS256 {
					t.Fatalf("signing method = %v, want HS256", token.Method)
				}
				return []byte(secret), nil
			}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
			if err != nil {
				t.Fatal(err)
			}
			if !token.Valid {
				t.Fatal("token is invalid")
			}
			if claims.Subject != "alice" {
				t.Fatalf("subject = %q, want alice", claims.Subject)
			}
			if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != test.ttl {
				t.Fatalf("lifetime = %s, want %s", got, test.ttl)
			}
		})
	}
}

func TestJWTSigningAlgorithmMatchesJJWTKeyStrength(t *testing.T) {
	for _, test := range []struct {
		keyBytes int
		method   *jwt.SigningMethodHMAC
	}{
		{keyBytes: 32, method: jwt.SigningMethodHS256},
		{keyBytes: 48, method: jwt.SigningMethodHS384},
		{keyBytes: 64, method: jwt.SigningMethodHS512},
	} {
		secret := strings.Repeat("s", test.keyBytes)
		issuer, err := NewJWTTokenIssuer(secret, time.Hour, 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := issuer.GenerateAccessToken("alice")
		if err != nil {
			t.Fatal(err)
		}
		token, err := jwt.Parse(encoded, func(token *jwt.Token) (any, error) {
			return []byte(secret), nil
		}, jwt.WithValidMethods([]string{test.method.Alg()}))
		if err != nil {
			t.Fatalf("key length %d: %v", test.keyBytes, err)
		}
		if token.Method != test.method {
			t.Errorf("key length %d: method = %v, want %v", test.keyBytes, token.Method, test.method)
		}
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
