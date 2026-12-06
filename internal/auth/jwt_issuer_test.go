package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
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
