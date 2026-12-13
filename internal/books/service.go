package books

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

var ErrInvalidBook = errors.New("invalid book")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int, genreName string, authorID *int, isAdult *bool) ([]Book, error) {
	if ownerID <= 0 || (authorID != nil && *authorID <= 0) {
		return nil, ErrInvalidBook
	}
	var code *int
	if genreName != "" {
		genre := Genre(genreName)
		parsed, ok := genreCode(genre)
		if !ok {
			return nil, ErrInvalidBook
		}
		code = &parsed
	}
	return s.repository.ListByOwner(ctx, ownerID, code, authorID, isAdult)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Book, error) {
	if id <= 0 || ownerID <= 0 {
		return Book{}, ErrInvalidBook
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, authorID int, link, note *string, genre Genre, isAdult bool, ownerID int) (Book, error) {
	if err := validateBook(name, authorID, link, genre, ownerID); err != nil {
		return Book{}, err
	}
	code, _ := genreCode(genre)
	return s.repository.Create(ctx, name, authorID, link, note, code, isAdult, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, authorID int, link, note *string, genre Genre, isAdult bool, version, ownerID int) (Book, error) {
	if id <= 0 || version < 0 {
		return Book{}, ErrInvalidBook
	}
	if err := validateBook(name, authorID, link, genre, ownerID); err != nil {
		return Book{}, err
	}
	code, _ := genreCode(genre)
	return s.repository.Update(ctx, id, name, authorID, link, note, code, isAdult, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidBook
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateBook(name string, authorID int, link *string, genre Genre, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 50 ||
		authorID <= 0 || ownerID <= 0 {
		return ErrInvalidBook
	}
	if _, ok := genreCode(genre); !ok {
		return ErrInvalidBook
	}
	if link != nil {
		if utf8.RuneCountInString(*link) > 255 {
			return ErrInvalidBook
		}
		parsed, err := url.ParseRequestURI(*link)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return ErrInvalidBook
		}
	}
	return nil
}
