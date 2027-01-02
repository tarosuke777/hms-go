package assetitems

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid asset item")
	ErrNotFound = errors.New("asset item not found")
	ErrConflict = errors.New("asset item version conflict")
)

const (
	CategorySaving     = "SAVING"
	CategoryInvestment = "INVESTMENT"
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }

func (s *Service) List(c context.Context, u int) ([]AssetItem, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	return s.r.List(c, u)
}

func (s *Service) Get(c context.Context, id, u int) (AssetItem, error) {
	if id <= 0 || u <= 0 {
		return AssetItem{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}

func (s *Service) Save(c context.Context, item AssetItem, u int) (AssetItem, error) {
	if u <= 0 || strings.TrimSpace(item.Name) == "" || utf8.RuneCountInString(item.Name) > 100 || !isValidCategory(item.Category) || item.Version < 0 {
		return AssetItem{}, ErrInvalid
	}
	if item.Note != nil && utf8.RuneCountInString(*item.Note) > 255 {
		return AssetItem{}, ErrInvalid
	}
	return s.r.Save(c, item, u)
}

func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}

func isValidCategory(value string) bool {
	switch value {
	case CategorySaving, CategoryInvestment:
		return true
	default:
		return false
	}
}
