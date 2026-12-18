package tasks

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidTask = errors.New("invalid task")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int, statusCode, categoryCode *int) ([]Task, error) {
	if ownerID <= 0 ||
		(statusCode != nil && !isValidStatus(Status(*statusCode))) ||
		(categoryCode != nil && !isValidCategory(Category(*categoryCode))) {
		return nil, ErrInvalidTask
	}
	return s.repository.ListByOwner(ctx, ownerID, statusCode, categoryCode)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Task, error) {
	if id <= 0 || ownerID <= 0 {
		return Task{}, ErrInvalidTask
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, task Task, ownerID int) (Task, error) {
	if err := validateTask(task, ownerID); err != nil {
		return Task{}, err
	}
	return s.repository.Create(ctx, task, ownerID)
}

func (s *Service) Update(ctx context.Context, task Task, version, ownerID int) (Task, error) {
	if task.ID <= 0 || version < 0 {
		return Task{}, ErrInvalidTask
	}
	if err := validateTask(task, ownerID); err != nil {
		return Task{}, err
	}
	return s.repository.Update(ctx, task, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidTask
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateTask(task Task, ownerID int) error {
	if ownerID <= 0 || (task.Name != nil &&
		(strings.TrimSpace(*task.Name) == "" || utf8.RuneCountInString(*task.Name) > 50)) ||
		!isValidStatus(task.Status) || !isValidCategory(task.Category) {
		return ErrInvalidTask
	}
	if task.Importance != nil && !isValidPriority(*task.Importance) {
		return ErrInvalidTask
	}
	if task.Urgency != nil && !isValidPriority(*task.Urgency) {
		return ErrInvalidTask
	}
	return nil
}
