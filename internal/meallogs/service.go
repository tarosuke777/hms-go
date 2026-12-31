package meallogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid meal log")
	ErrNotFound = errors.New("meal log not found")
	ErrConflict = errors.New("meal log version conflict")
)

const (
	MealTypeBreakfast = "breakfast"
	MealTypeLunch     = "lunch"
	MealTypeDinner    = "dinner"
	MealTypeSnack     = "snack"
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }
func (s *Service) List(c context.Context, u int, d *string) ([]MealLog, error) {
	if u <= 0 {
		return nil, ErrInvalid
	}
	if d != nil {
		if _, e := time.Parse("2006-01-02", *d); e != nil {
			return nil, ErrInvalid
		}
	}
	return s.r.List(c, u, d)
}
func (s *Service) DailySummary(c context.Context, u int, startDate, endDate *string) ([]DailyNutritionSummary, error) {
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
func (s *Service) Get(c context.Context, id, u int) (MealLog, error) {
	if id <= 0 || u <= 0 {
		return MealLog{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}
func (s *Service) Save(c context.Context, m MealLog, u int) (MealLog, error) {
	d, e := time.Parse("2006-01-02", m.EatenDate)
	if u <= 0 || e != nil || d.Format("2006-01-02") != m.EatenDate || m.FoodID <= 0 || m.Version < 0 {
		return MealLog{}, ErrInvalid
	}
	if m.MealType != nil && !isValidMealType(*m.MealType) {
		return MealLog{}, ErrInvalid
	}
	if m.Note != nil && utf8.RuneCountInString(*m.Note) > 255 {
		return MealLog{}, ErrInvalid
	}
	return s.r.Save(c, m, u)
}

func isValidMealType(value string) bool {
	switch value {
	case MealTypeBreakfast, MealTypeLunch, MealTypeDinner, MealTypeSnack:
		return true
	default:
		return false
	}
}
func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}
