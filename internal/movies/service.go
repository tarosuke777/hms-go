package movies

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidMovie = errors.New("invalid movie")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int, castID, genreCode *int, isAdult *bool) ([]Movie, error) {
	if ownerID <= 0 || (castID != nil && *castID <= 0) ||
		(genreCode != nil && !isValidGenre(Genre(*genreCode))) {
		return nil, ErrInvalidMovie
	}
	return s.repository.ListByOwner(ctx, ownerID, castID, genreCode, isAdult)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Movie, error) {
	if id <= 0 || ownerID <= 0 {
		return Movie{}, ErrInvalidMovie
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, castID *int, link, note *string, genreCode int, isAdult bool, ownerID int) (Movie, error) {
	if err := validateMovie(name, castID, link, genreCode, ownerID); err != nil {
		return Movie{}, err
	}
	return s.repository.Create(ctx, name, castID, link, note, genreCode, isAdult, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, castID *int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Movie, error) {
	if id <= 0 || version < 0 {
		return Movie{}, ErrInvalidMovie
	}
	if err := validateMovie(name, castID, link, genreCode, ownerID); err != nil {
		return Movie{}, err
	}
	return s.repository.Update(ctx, id, name, castID, link, note, genreCode, isAdult, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidMovie
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateMovie(name string, castID *int, link *string, genreCode, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 ||
		(castID != nil && *castID <= 0) || ownerID <= 0 || !isValidGenre(Genre(genreCode)) {
		return ErrInvalidMovie
	}
	if link != nil && utf8.RuneCountInString(*link) > 255 {
		return ErrInvalidMovie
	}
	return nil
}
