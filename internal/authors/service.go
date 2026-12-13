package authors

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidAuthor = errors.New("invalid author")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]Author, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidAuthor
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Author, error) {
	if id <= 0 || ownerID <= 0 {
		return Author{}, ErrInvalidAuthor
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, ownerID int) (Author, error) {
	if err := validateAuthor(name, ownerID); err != nil {
		return Author{}, err
	}
	return s.repository.Create(ctx, name, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, version, ownerID int) (Author, error) {
	if id <= 0 || version < 0 {
		return Author{}, ErrInvalidAuthor
	}
	if err := validateAuthor(name, ownerID); err != nil {
		return Author{}, err
	}
	return s.repository.Update(ctx, id, name, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidAuthor
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateAuthor(name string, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 || ownerID <= 0 {
		return ErrInvalidAuthor
	}
	return nil
}
