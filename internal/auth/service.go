package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Authenticator interface {
	Authenticate(r *http.Request, username, password string) (string, error)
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

func (a *DatabaseAuthenticator) Authenticate(r *http.Request, username, password string) (string, error) {
	user, err := a.users.FindByName(r.Context(), username)
	if errors.Is(err, ErrUserNotFound) {
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("load user: %w", err)
	}

	if user.Role != 1 && user.Role != 2 {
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
	return i.generate(username, i.accessTTL)
}

func (i *JWTTokenIssuer) GenerateRefreshToken(username string) (string, error) {
	return i.generate(username, i.refreshTTL)
}

func (i *JWTTokenIssuer) generate(username string, ttl time.Duration) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(i.signingMethod, jwt.RegisteredClaims{
		Subject:   username,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	})
	return token.SignedString(i.secret)
}
