package timecategories

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid time category")
	ErrNotFound = errors.New("time category not found")
	ErrConflict = errors.New("time category version conflict")
)

const (
	GroupCodeAdvance   = "advance"
	GroupCodeCondition = "condition"
	GroupCodeLeisure   = "leisure"
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }

func (s *Service) List(c context.Context, u int) ([]TimeCategory, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	return s.r.List(c, u)
}

func (s *Service) Get(c context.Context, id, u int) (TimeCategory, error) {
	if id <= 0 || u <= 0 {
		return TimeCategory{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}

func (s *Service) Save(c context.Context, tc TimeCategory, u int) (TimeCategory, error) {
	if u <= 0 || strings.TrimSpace(tc.Name) == "" || utf8.RuneCountInString(tc.Name) > 64 || !isValidGroupCode(tc.GroupCode) || tc.Version < 0 {
		return TimeCategory{}, ErrInvalid
	}
	return s.r.Save(c, tc, u)
}

func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}

func isValidGroupCode(value string) bool {
	switch value {
	case GroupCodeAdvance, GroupCodeCondition, GroupCodeLeisure:
		return true
	default:
		return false
	}
}
