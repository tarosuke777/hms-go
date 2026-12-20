package bookreadinglogs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
)

var ErrInvalidReadingLog = errors.New("invalid book reading log")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int, bookID *int) ([]ReadingLog, error) {
	if ownerID <= 0 || (bookID != nil && *bookID <= 0) {
		return nil, ErrInvalidReadingLog
	}
	return s.repository.ListByOwner(ctx, ownerID, bookID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (ReadingLog, error) {
	if id <= 0 || ownerID <= 0 {
		return ReadingLog{}, ErrInvalidReadingLog
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, log ReadingLog, ownerID int) (ReadingLog, error) {
	if err := validateReadingLog(log, ownerID); err != nil {
		return ReadingLog{}, err
	}
	return s.repository.Create(ctx, log, ownerID)
}

func (s *Service) Update(ctx context.Context, log ReadingLog, version, ownerID int) (ReadingLog, error) {
	if log.ID <= 0 || version < 0 {
		return ReadingLog{}, ErrInvalidReadingLog
	}
	if err := validateReadingLog(log, ownerID); err != nil {
		return ReadingLog{}, err
	}
	return s.repository.Update(ctx, log, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidReadingLog
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateReadingLog(log ReadingLog, ownerID int) error {
	if ownerID <= 0 || log.BookID <= 0 || log.ReadDate.IsZero() {
		return ErrInvalidReadingLog
	}
	if log.Memo != nil && utf8.RuneCountInString(*log.Memo) > 65535 {
		return ErrInvalidReadingLog
	}
	return nil
}

func ParseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, ErrInvalidReadingLog
	}
	return date, nil
}
