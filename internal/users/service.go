package users

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"hms/internal/auth"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidUser = errors.New("invalid user")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context) ([]User, error) {
	return s.repository.List(ctx)
}

func (s *Service) Get(ctx context.Context, id int) (User, error) {
	if id <= 0 {
		return User{}, ErrInvalidUser
	}
	return s.repository.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, name, password, role string, actorID int) (User, error) {
	if err := validateName(name); err != nil {
		return User{}, err
	}
	if err := validatePassword(password); err != nil {
		return User{}, err
	}
	roleValue, err := parseRole(role, true)
	if err != nil {
		return User{}, err
	}
	passwordHash, err := encodePassword(password)
	if err != nil {
		return User{}, err
	}
	return s.repository.Create(ctx, name, passwordHash, roleValue, actorID)
}

func (s *Service) Update(ctx context.Context, id int, name, password, role string, version, actorID int) (User, error) {
	if id <= 0 || version < 0 {
		return User{}, ErrInvalidUser
	}
	if err := validateName(name); err != nil {
		return User{}, err
	}
	roleValue, err := parseRole(role, false)
	if err != nil {
		return User{}, err
	}

	var passwordHash *string
	if password != "" {
		if err := validatePassword(password); err != nil {
			return User{}, err
		}
		encoded, err := encodePassword(password)
		if err != nil {
			return User{}, err
		}
		passwordHash = &encoded
	}
	return s.repository.Update(ctx, id, name, passwordHash, roleValue, version, actorID)
}

func validateName(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 {
		return ErrInvalidUser
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 4 || len(password) > 20 {
		return ErrInvalidUser
	}
	for _, char := range password {
		if (char < 'a' || char > 'z') &&
			(char < 'A' || char > 'Z') &&
			(char < '0' || char > '9') {
			return ErrInvalidUser
		}
	}
	return nil
}

func parseRole(role string, allowDefault bool) (int, error) {
	switch role {
	case "ADMIN":
		return auth.RoleAdmin, nil
	case "GENERAL":
		return auth.RoleGeneral, nil
	case "":
		if allowDefault {
			return auth.RoleGeneral, nil
		}
	}
	return 0, ErrInvalidUser
}

func encodePassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return "{bcrypt}" + string(hash), nil
}

func roleName(role int) string {
	switch role {
	case auth.RoleAdmin:
		return "ADMIN"
	case auth.RoleGeneral:
		return "GENERAL"
	default:
		return "UNKNOWN"
	}
}
