package codinglogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var ErrInvalidCodingLog = errors.New("invalid coding log")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}
func (s *Service) List(ctx context.Context, ownerID int) ([]CodingLog, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidCodingLog
	}
	return s.repository.ListByOwner(ctx, ownerID)
}
func (s *Service) Get(ctx context.Context, id, ownerID int) (CodingLog, error) {
	if id <= 0 || ownerID <= 0 {
		return CodingLog{}, ErrInvalidCodingLog
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}
func (s *Service) Create(ctx context.Context, log CodingLog, ownerID int) (CodingLog, error) {
	if err := validateCodingLog(log, ownerID); err != nil {
		return CodingLog{}, err
	}
	return s.repository.Create(ctx, log, ownerID)
}
func (s *Service) Update(ctx context.Context, log CodingLog, version, ownerID int) (CodingLog, error) {
	if log.ID <= 0 || version < 0 {
		return CodingLog{}, ErrInvalidCodingLog
	}
	if err := validateCodingLog(log, ownerID); err != nil {
		return CodingLog{}, err
	}
	return s.repository.Update(ctx, log, version, ownerID)
}
func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidCodingLog
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}
func validateCodingLog(log CodingLog, ownerID int) error {
	if ownerID <= 0 || log.SolvedDate.IsZero() || len(log.ProblemURL) == 0 ||
		utf8.RuneCountInString(log.ProblemURL) > 512 ||
		(log.Memo != nil && utf8.RuneCountInString(*log.Memo) > 65535) {
		return ErrInvalidCodingLog
	}
	return nil
}
func parseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, ErrInvalidCodingLog
	}
	return date, nil
}
