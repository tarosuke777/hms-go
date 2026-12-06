package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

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
