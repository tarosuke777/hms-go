package businesses

import (
	"context"
	"strings"
	"unicode/utf8"
)

type Service struct{ repo Repository }

func NewService(r Repository) *Service { return &Service{repo: r} }
func (s *Service) List(ctx context.Context, owner int) ([]Business, error) {
	if owner <= 0 {
		return nil, ErrInvalid
	}
	return s.repo.List(ctx, owner)
}
func (s *Service) Get(ctx context.Context, id, owner int) (Business, error) {
	if id <= 0 || owner <= 0 {
		return Business{}, ErrInvalid
	}
	return s.repo.Get(ctx, id, owner)
}
func (s *Service) Create(ctx context.Context, b Business, owner int) (Business, error) {
	if err := validate(b, owner); err != nil {
		return Business{}, err
	}
	return s.repo.Create(ctx, b, owner)
}
func (s *Service) Update(ctx context.Context, b Business, version, owner int) (Business, error) {
	if b.ID <= 0 || version < 0 {
		return Business{}, ErrInvalid
	}
	if err := validate(b, owner); err != nil {
		return Business{}, err
	}
	return s.repo.Update(ctx, b, version, owner)
}
func (s *Service) Delete(ctx context.Context, id, owner int) error {
	if id <= 0 || owner <= 0 {
		return ErrInvalid
	}
	return s.repo.Delete(ctx, id, owner)
}
func (s *Service) GetCanvas(ctx context.Context, id, owner int) (Canvas, error) {
	if id <= 0 || owner <= 0 {
		return Canvas{}, ErrInvalid
	}
	return s.repo.GetCanvas(ctx, id, owner)
}
func (s *Service) SaveCanvas(ctx context.Context, c Canvas, version, owner int, create bool) (Canvas, error) {
	if c.BusinessID <= 0 || owner <= 0 || version < 0 {
		return Canvas{}, ErrInvalid
	}
	if !create && c.ID <= 0 {
		return Canvas{}, ErrInvalid
	}
	return s.repo.SaveCanvas(ctx, c, version, owner)
}
func (s *Service) DeleteCanvas(ctx context.Context, id, owner int) error {
	if id <= 0 || owner <= 0 {
		return ErrInvalid
	}
	return s.repo.DeleteCanvas(ctx, id, owner)
}
func validate(b Business, owner int) error {
	if strings.TrimSpace(b.Name) == "" || utf8.RuneCountInString(b.Name) > 255 || utf8.RuneCountInString(b.Genre) > 50 || utf8.RuneCountInString(b.Status) > 50 || b.Genre == "" || b.Status == "" || owner <= 0 {
		return ErrInvalid
	}
	return nil
}
