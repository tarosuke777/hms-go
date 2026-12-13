package artists

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidArtist = errors.New("invalid artist")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]Artist, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidArtist
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Artist, error) {
	if id <= 0 || ownerID <= 0 {
		return Artist{}, ErrInvalidArtist
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, ownerID int) (Artist, error) {
	if err := validateArtist(name, ownerID); err != nil {
		return Artist{}, err
	}
	return s.repository.Create(ctx, name, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, version, ownerID int) (Artist, error) {
	if id <= 0 || version < 0 {
		return Artist{}, ErrInvalidArtist
	}
	if err := validateArtist(name, ownerID); err != nil {
		return Artist{}, err
	}
	return s.repository.Update(ctx, id, name, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidArtist
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateArtist(name string, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 || ownerID <= 0 {
		return ErrInvalidArtist
	}
	return nil
}
