package music

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidMusic = errors.New("invalid music")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int, artistID *int) ([]Music, error) {
	if ownerID <= 0 || (artistID != nil && *artistID <= 0) {
		return nil, ErrInvalidMusic
	}
	return s.repository.ListByOwner(ctx, ownerID, artistID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Music, error) {
	if id <= 0 || ownerID <= 0 {
		return Music{}, ErrInvalidMusic
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, artistID *int, link string, ownerID int) (Music, error) {
	if err := validateMusic(name, artistID, link, ownerID); err != nil {
		return Music{}, err
	}
	return s.repository.Create(ctx, name, artistID, link, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, artistID *int, link string, version, ownerID int) (Music, error) {
	if id <= 0 || version < 0 {
		return Music{}, ErrInvalidMusic
	}
	if err := validateMusic(name, artistID, link, ownerID); err != nil {
		return Music{}, err
	}
	return s.repository.Update(ctx, id, name, artistID, link, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidMusic
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateMusic(name string, artistID *int, link string, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 ||
		(ownerID <= 0) || (artistID != nil && *artistID <= 0) || utf8.RuneCountInString(link) > 255 {
		return ErrInvalidMusic
	}
	return nil
}
