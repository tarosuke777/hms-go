package casts

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidCast = errors.New("invalid cast")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]Cast, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidCast
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Cast, error) {
	if id <= 0 || ownerID <= 0 {
		return Cast{}, ErrInvalidCast
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, link *string, ownerID int) (Cast, error) {
	if err := validateCast(name, link, ownerID); err != nil {
		return Cast{}, err
	}
	return s.repository.Create(ctx, name, link, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, link *string, version, ownerID int) (Cast, error) {
	if id <= 0 || version < 0 {
		return Cast{}, ErrInvalidCast
	}
	if err := validateCast(name, link, ownerID); err != nil {
		return Cast{}, err
	}
	return s.repository.Update(ctx, id, name, link, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidCast
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateCast(name string, link *string, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 || ownerID <= 0 {
		return ErrInvalidCast
	}
	if link != nil && utf8.RuneCountInString(*link) > 255 {
		return ErrInvalidCast
	}
	return nil
}
