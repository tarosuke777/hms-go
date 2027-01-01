package timelogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid time log")
	ErrNotFound = errors.New("time log not found")
	ErrConflict = errors.New("time log version conflict")
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }

func (s *Service) List(c context.Context, u int, d *string) ([]TimeLog, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	if d != nil && !isValidDate(*d) {
		return nil, ErrInvalid
	}
	return s.r.List(c, u, d)
}

func (s *Service) DailySummary(c context.Context, u int, startDate, endDate *string) ([]DailyTimeSummary, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	if startDate != nil && !isValidDate(*startDate) {
		return nil, ErrInvalid
	}
	if endDate != nil && !isValidDate(*endDate) {
		return nil, ErrInvalid
	}
	if startDate != nil && endDate != nil && *startDate > *endDate {
		return nil, ErrInvalid
	}
	return s.r.DailySummary(c, u, startDate, endDate)
}

func isValidDate(value string) bool {
	d, e := time.Parse("2006-01-02", value)
	return e == nil && d.Format("2006-01-02") == value
}

func (s *Service) Get(c context.Context, id, u int) (TimeLog, error) {
	if id <= 0 || u <= 0 {
		return TimeLog{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}

func (s *Service) Save(c context.Context, tl TimeLog, u int) (TimeLog, error) {
	if u <= 0 || !isValidDate(tl.LogDate) || tl.CategoryID <= 0 || tl.Minutes < 0 || tl.Seconds < 0 || tl.Seconds >= 60 || tl.Version < 0 {
		return TimeLog{}, ErrInvalid
	}
	if tl.Memo != nil && utf8.RuneCountInString(*tl.Memo) > 255 {
		return TimeLog{}, ErrInvalid
	}
	return s.r.Save(c, tl, u)
}

func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}
