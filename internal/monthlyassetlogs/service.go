package monthlyassetlogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid monthly asset log")
	ErrNotFound = errors.New("monthly asset log not found")
	ErrConflict = errors.New("monthly asset log version conflict")
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }

func (s *Service) List(c context.Context, u int, targetMonth *string) ([]MonthlyAssetLog, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	if targetMonth != nil && !isValidMonth(*targetMonth) {
		return nil, ErrInvalid
	}
	return s.r.List(c, u, targetMonth)
}

func (s *Service) MonthlySummary(c context.Context, u int, startMonth, endMonth *string) ([]MonthlyAssetSummary, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	if startMonth != nil && !isValidMonth(*startMonth) {
		return nil, ErrInvalid
	}
	if endMonth != nil && !isValidMonth(*endMonth) {
		return nil, ErrInvalid
	}
	if startMonth != nil && endMonth != nil && *startMonth > *endMonth {
		return nil, ErrInvalid
	}
	return s.r.MonthlySummary(c, u, startMonth, endMonth)
}

func isValidMonth(value string) bool {
	m, e := time.Parse("2006-01", value)
	return e == nil && m.Format("2006-01") == value
}

func (s *Service) Get(c context.Context, id, u int) (MonthlyAssetLog, error) {
	if id <= 0 || u <= 0 {
		return MonthlyAssetLog{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}

func (s *Service) Save(c context.Context, l MonthlyAssetLog, u int) (MonthlyAssetLog, error) {
	if u <= 0 || l.AssetItemID <= 0 || !isValidMonth(l.TargetMonth) || l.Version < 0 {
		return MonthlyAssetLog{}, ErrInvalid
	}
	if l.Memo != nil && utf8.RuneCountInString(*l.Memo) > 255 {
		return MonthlyAssetLog{}, ErrInvalid
	}
	return s.r.Save(c, l, u)
}

func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}
