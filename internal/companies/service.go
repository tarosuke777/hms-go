package companies

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidCompany = errors.New("invalid company")

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]Company, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidCompany
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (Company, error) {
	if id <= 0 || ownerID <= 0 {
		return Company{}, ErrInvalidCompany
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, name string, note, jobApplicationHistory *string, ownerID int) (Company, error) {
	if err := validateCompany(name, ownerID); err != nil {
		return Company{}, err
	}
	return s.repository.Create(ctx, name, note, jobApplicationHistory, ownerID)
}

func (s *Service) Update(ctx context.Context, id int, name string, note, jobApplicationHistory *string, version, ownerID int) (Company, error) {
	if id <= 0 || version < 0 {
		return Company{}, ErrInvalidCompany
	}
	if err := validateCompany(name, ownerID); err != nil {
		return Company{}, err
	}
	return s.repository.Update(ctx, id, name, note, jobApplicationHistory, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidCompany
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func validateCompany(name string, ownerID int) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 255 || ownerID <= 0 {
		return ErrInvalidCompany
	}
	return nil
}
