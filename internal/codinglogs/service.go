package codinglogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid         = errors.New("invalid coding log")
	ErrNotFound        = errors.New("coding log not found")
	ErrVersionConflict = errors.New("coding log version conflict")
)

type CodingLog struct {
	ID         int
	ProblemURL string
	SolvedDate time.Time
	Memo       *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CreatedBy  int
	UpdatedBy  int
	Version    int
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }
func (s *Service) List(ctx context.Context, owner int) ([]CodingLog, error) {
	if owner <= 0 {
		return nil, ErrInvalid
	}
	return s.repo.List(ctx, owner)
}
func (s *Service) Get(ctx context.Context, id, owner int) (CodingLog, error) {
	if id <= 0 || owner <= 0 {
		return CodingLog{}, ErrInvalid
	}
	return s.repo.Get(ctx, id, owner)
}
func (s *Service) Create(ctx context.Context, v CodingLog, owner int) (CodingLog, error) {
	if err := validate(v, owner); err != nil {
		return CodingLog{}, err
	}
	return s.repo.Create(ctx, v, owner)
}
func (s *Service) Update(ctx context.Context, v CodingLog, version, owner int) (CodingLog, error) {
	if v.ID <= 0 || version < 0 {
		return CodingLog{}, ErrInvalid
	}
	if err := validate(v, owner); err != nil {
		return CodingLog{}, err
	}
	return s.repo.Update(ctx, v, version, owner)
}
func (s *Service) Delete(ctx context.Context, id, owner int) error {
	if id <= 0 || owner <= 0 {
		return ErrInvalid
	}
	return s.repo.Delete(ctx, id, owner)
}
func validate(v CodingLog, owner int) error {
	if owner <= 0 || v.SolvedDate.IsZero() || len(v.ProblemURL) == 0 || utf8.RuneCountInString(v.ProblemURL) > 512 || v.Memo != nil && utf8.RuneCountInString(*v.Memo) > 65535 {
		return ErrInvalid
	}
	return nil
}
func ParseDate(s string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, ErrInvalid
	}
	return d, nil
}
