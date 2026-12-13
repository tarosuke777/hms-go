package trainings

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidTraining = errors.New("invalid training")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]Training, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidTraining
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Training, error) {
	if id <= 0 || ownerID <= 0 {
		return Training{}, ErrInvalidTraining
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, training Training, ownerID int) (Training, error) {
	if ownerID <= 0 || training.TrainingDate.IsZero() {
		return Training{}, ErrInvalidTraining
	}
	return s.repository.Create(ctx, training, ownerID)
}

func (s *Service) Update(ctx context.Context, training Training, version, ownerID int) (Training, error) {
	if training.ID <= 0 || version < 0 || ownerID <= 0 || training.TrainingDate.IsZero() {
		return Training{}, ErrInvalidTraining
	}
	return s.repository.Update(ctx, training, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidTraining
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func parseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, ErrInvalidTraining
	}
	return date, nil
}
