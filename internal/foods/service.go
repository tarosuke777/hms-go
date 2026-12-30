package foods

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid food")
	ErrNotFound = errors.New("food not found")
	ErrConflict = errors.New("food version conflict")
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }
func (s *Service) List(c context.Context, u int) ([]Food, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	return s.r.List(c, u)
}
func (s *Service) Get(c context.Context, id, u int) (Food, error) {
	if id <= 0 || u <= 0 {
		return Food{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}
func (s *Service) Save(c context.Context, f Food, u int) (Food, error) {
	if u <= 0 || strings.TrimSpace(f.Name) == "" || utf8.RuneCountInString(f.Name) > 120 || f.CaloriesKcal < 0 || f.ProteinG < 0 || f.FatG < 0 || f.CarbsG < 0 || f.Version < 0 {
		return Food{}, ErrInvalid
	}
	if f.ID > 0 {
		return s.r.Save(c, f, u)
	}
	return s.r.Save(c, f, u)
}
func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}
