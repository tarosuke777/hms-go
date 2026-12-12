package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Authenticator interface {
	Authenticate(ctx context.Context, username, password string) (string, error)
}

type TokenIssuer interface {
	GenerateAccessToken(username string) (string, error)
	GenerateRefreshToken(username string) (string, error)
}

type DatabaseAuthenticator struct {
	users UserRepository
}

func NewDatabaseAuthenticator(users UserRepository) *DatabaseAuthenticator {
	return &DatabaseAuthenticator{users: users}
}

func (a *DatabaseAuthenticator) Authenticate(ctx context.Context, username, password string) (string, error) {
	user, err := a.users.FindByName(ctx, username)
	if errors.Is(err, ErrUserNotFound) {
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("load user: %w", err)
	}

	if user.Role != RoleAdmin && user.Role != RoleGeneral {
		return "", fmt.Errorf("user %q has unsupported role %d", user.Name, user.Role)
	}
	if err := verifyPassword(user.PasswordHash, password); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("verify stored password: %w", err)
	}
	return user.Name, nil
}

func verifyPassword(encodedPassword, password string) error {
	hash, ok := strings.CutPrefix(encodedPassword, "{bcrypt}")
	if !ok {
		return errors.New("unsupported password encoding")
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

type JWTTokenIssuer struct {
	secret        []byte
	signingMethod jwt.SigningMethod
	accessTTL     time.Duration
	refreshTTL    time.Duration
}

type tokenClaims struct {
	TokenUse string `json:"token_use,omitempty"`
	jwt.RegisteredClaims
}

func NewJWTTokenIssuer(secret string, accessTTL, refreshTTL time.Duration) (*JWTTokenIssuer, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT secret must be at least 32 bytes")
	}
	if accessTTL <= 0 || refreshTTL <= 0 {
		return nil, errors.New("token lifetimes must be positive")
	}
	signingMethod := jwt.SigningMethodHS256
	if len(secret) >= 64 {
		signingMethod = jwt.SigningMethodHS512
	} else if len(secret) >= 48 {
		signingMethod = jwt.SigningMethodHS384
	}
	return &JWTTokenIssuer{
		secret:        []byte(secret),
		signingMethod: signingMethod,
		accessTTL:     accessTTL,
		refreshTTL:    refreshTTL,
	}, nil
}

func (i *JWTTokenIssuer) GenerateAccessToken(username string) (string, error) {
	return i.generate(username, i.accessTTL, "access")
}

func (i *JWTTokenIssuer) GenerateRefreshToken(username string) (string, error) {
	return i.generate(username, i.refreshTTL, "refresh")
}

func (i *JWTTokenIssuer) generate(username string, ttl time.Duration, tokenUse string) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(i.signingMethod, tokenClaims{
		TokenUse: tokenUse,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	})
	return token.SignedString(i.secret)
}

func (i *JWTTokenIssuer) ParseAccessToken(encoded string) (string, error) {
	if i == nil {
		return "", ErrInvalidToken
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(
		encoded,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Method.Alg() != i.signingMethod.Alg() {
				return nil, ErrInvalidToken
			}
			return i.secret, nil
		},
		jwt.WithValidMethods([]string{i.signingMethod.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil || token == nil || !token.Valid || claims.Subject == "" || claims.IssuedAt == nil || claims.ExpiresAt == nil {
		return "", ErrInvalidToken
	}

	// Spring JWTs do not include token_use, so their access/refresh distinction
	// is enforced by the configured access-token lifetime.
	lifetime := claims.ExpiresAt.Sub(claims.IssuedAt.Time)
	if lifetime <= 0 || lifetime > i.accessTTL {
		return "", ErrInvalidToken
	}
	if claims.TokenUse != "" && claims.TokenUse != "access" {
		return "", ErrInvalidToken
	}
	return claims.Subject, nil
}
