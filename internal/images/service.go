package images

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidImage = errors.New("invalid image")

type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }
func (s *Service) List(ctx context.Context, genre *string, ownerID int) ([]Image, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidImage
	}
	if genre != nil && *genre != "photo" && *genre != "illust" {
		return nil, ErrInvalidImage
	}
	return s.repository.ListByOwner(ctx, ownerID, genre)
}
func (s *Service) Get(ctx context.Context, id, ownerID int) (Image, error) {
	if id <= 0 || ownerID <= 0 {
		return Image{}, ErrInvalidImage
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}
func (s *Service) Create(ctx context.Context, fileName string, genre, name *string, ownerID int) (Image, error) {
	if err := validateImage(fileName, genre, name, ownerID); err != nil {
		return Image{}, err
	}
	return s.repository.Create(ctx, fileName, genre, name, ownerID)
}
func (s *Service) Update(ctx context.Context, id int, genre, name *string, version, ownerID int) (Image, error) {
	if id <= 0 || version < 0 {
		return Image{}, ErrInvalidImage
	}
	if err := validateImageFields(genre, name, ownerID); err != nil {
		return Image{}, err
	}
	return s.repository.Update(ctx, id, genre, name, version, ownerID)
}
func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidImage
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}
func validateImage(fileName string, genre, name *string, ownerID int) error {
	if strings.TrimSpace(fileName) == "" || utf8.RuneCountInString(fileName) > 255 {
		return ErrInvalidImage
	}
	return validateImageFields(genre, name, ownerID)
}
func validateImageFields(genre, name *string, ownerID int) error {
	if ownerID <= 0 {
		return ErrInvalidImage
	}
	if genre != nil && *genre != "photo" && *genre != "illust" {
		return ErrInvalidImage
	}
	if name != nil && utf8.RuneCountInString(*name) > 255 {
		return ErrInvalidImage
	}
	return nil
}
