package trainingmenus

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidMenu = errors.New("invalid training menu")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]TrainingMenu, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidMenu
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (TrainingMenu, error) {
	if id <= 0 || ownerID <= 0 {
		return TrainingMenu{}, ErrInvalidMenu
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, menu TrainingMenu, ownerID int) (TrainingMenu, error) {
	if err := validateMenu(menu, ownerID); err != nil {
		return TrainingMenu{}, err
	}
	return s.repository.Create(ctx, menu, ownerID)
}

func (s *Service) Update(ctx context.Context, menu TrainingMenu, version, ownerID int) (TrainingMenu, error) {
	if menu.ID <= 0 || version < 0 {
		return TrainingMenu{}, ErrInvalidMenu
	}
	if err := validateMenu(menu, ownerID); err != nil {
		return TrainingMenu{}, err
	}
	return s.repository.Update(ctx, menu, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidMenu
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateMenu(menu TrainingMenu, ownerID int) error {
	if strings.TrimSpace(menu.Name) == "" || utf8.RuneCountInString(menu.Name) > 50 || ownerID <= 0 {
		return ErrInvalidMenu
	}
	if menu.TargetAreaID != nil && !IsValidTargetArea(*menu.TargetAreaID) {
		return ErrInvalidMenu
	}
	if menu.Link != nil && utf8.RuneCountInString(*menu.Link) > 255 {
		return ErrInvalidMenu
	}
	return nil
}
