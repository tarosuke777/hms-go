package diaries

import (
	"context"
	"unicode/utf8"
)

type Repository interface {
	ListByOwner(context.Context, int) ([]Diary, error)
	FindByIDAndOwner(context.Context, int, int) (Diary, error)
	Create(context.Context, Diary, int) (Diary, error)
	Update(context.Context, Diary, int, int) (Diary, error)
	DeleteByIDAndOwner(context.Context, int, int) error
}

type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }
func (s *Service) List(ctx context.Context, ownerID int) ([]Diary, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidDiary
	}
	return s.repository.ListByOwner(ctx, ownerID)
}
func (s *Service) Get(ctx context.Context, id, ownerID int) (Diary, error) {
	if id <= 0 || ownerID <= 0 {
		return Diary{}, ErrInvalidDiary
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}
func (s *Service) Create(ctx context.Context, diary Diary, ownerID int) (Diary, error) {
	if err := validate(diary, ownerID); err != nil {
		return Diary{}, err
	}
	return s.repository.Create(ctx, diary, ownerID)
}
func (s *Service) Update(ctx context.Context, diary Diary, version, ownerID int) (Diary, error) {
	if diary.ID <= 0 || version < 0 {
		return Diary{}, ErrInvalidDiary
	}
	if err := validate(diary, ownerID); err != nil {
		return Diary{}, err
	}
	return s.repository.Update(ctx, diary, version, ownerID)
}
func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidDiary
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}
func validate(d Diary, ownerID int) error {
	if ownerID <= 0 || d.DiaryDate.IsZero() {
		return ErrInvalidDiary
	}
	for _, value := range []*string{d.TodoPlan, d.TodoActual, d.CommentPlan, d.CommentActual} {
		if value != nil && utf8.RuneCountInString(*value) > 255 {
			return ErrInvalidDiary
		}
	}
	return nil
}
