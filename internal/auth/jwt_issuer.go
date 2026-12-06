package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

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
