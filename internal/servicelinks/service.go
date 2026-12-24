package servicelinks

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

var ErrInvalidServiceLink = errors.New("invalid service link")

type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }
func (s *Service) List(ctx context.Context, ownerID int) ([]ServiceLink, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidServiceLink
	}
	return s.repository.ListByOwner(ctx, ownerID)
}
func (s *Service) Get(ctx context.Context, id, ownerID int) (ServiceLink, error) {
	if id <= 0 || ownerID <= 0 {
		return ServiceLink{}, ErrInvalidServiceLink
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}
func (s *Service) Create(ctx context.Context, title string, description *string, linkURL string, ownerID int) (ServiceLink, error) {
	if err := validateServiceLink(title, linkURL, ownerID); err != nil {
		return ServiceLink{}, err
	}
	return s.repository.Create(ctx, title, description, linkURL, ownerID)
}
func (s *Service) Update(ctx context.Context, id int, title string, description *string, linkURL string, version, ownerID int) (ServiceLink, error) {
	if id <= 0 || version < 0 {
		return ServiceLink{}, ErrInvalidServiceLink
	}
	if err := validateServiceLink(title, linkURL, ownerID); err != nil {
		return ServiceLink{}, err
	}
	return s.repository.Update(ctx, id, title, description, linkURL, version, ownerID)
}
func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidServiceLink
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}
func validateServiceLink(title, linkURL string, ownerID int) error {
	if strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 100 || utf8.RuneCountInString(linkURL) == 0 || utf8.RuneCountInString(linkURL) > 512 || ownerID <= 0 {
		return ErrInvalidServiceLink
	}
	parsed, err := url.ParseRequestURI(linkURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ErrInvalidServiceLink
	}
	return nil
}
