package diaries

import (
	"context"
	"testing"
	"time"
)

type testRepository struct{ items []Diary }

func (r *testRepository) ListByOwner(_ context.Context, owner int) ([]Diary, error) {
	out := []Diary{}
	for _, d := range r.items {
		if d.CreatedBy == owner {
			out = append(out, d)
		}
	}
	return out, nil
}
func (r *testRepository) FindByIDAndOwner(_ context.Context, id, owner int) (Diary, error) {
	for _, d := range r.items {
		if d.ID == id && d.CreatedBy == owner {
			return d, nil
		}
	}
	return Diary{}, ErrDiaryNotFound
}
func (r *testRepository) Create(_ context.Context, d Diary, owner int) (Diary, error) {
	d.ID = len(r.items) + 1
	d.CreatedBy = owner
	d.UpdatedBy = owner
	d.Version = 0
	r.items = append(r.items, d)
	return d, nil
}
func (r *testRepository) Update(_ context.Context, d Diary, version, owner int) (Diary, error) {
	for i := range r.items {
		if r.items[i].ID == d.ID && r.items[i].CreatedBy == owner {
			if r.items[i].Version != version {
				return Diary{}, ErrVersionConflict
			}
			d.CreatedBy = owner
			d.UpdatedBy = owner
			d.Version = version + 1
			r.items[i] = d
			return d, nil
		}
	}
	return Diary{}, ErrDiaryNotFound
}
func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, owner int) error {
	for i, d := range r.items {
		if d.ID == id && d.CreatedBy == owner {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return ErrDiaryNotFound
}

func TestServiceValidatesAndScopesDiaries(t *testing.T) {
	repo := &testRepository{items: []Diary{{ID: 1, DiaryDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), CreatedBy: 42}, {ID: 2, DiaryDate: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), CreatedBy: 7}}}
	s := NewService(repo)
	items, err := s.List(context.Background(), 42)
	if err != nil || len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
	if _, err := s.Create(context.Background(), Diary{}, 42); err != ErrInvalidDiary {
		t.Fatalf("invalid create error = %v", err)
	}
	date := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	created, err := s.Create(context.Background(), Diary{DiaryDate: date}, 42)
	if err != nil || created.CreatedBy != 42 {
		t.Fatalf("Create = %+v, %v", created, err)
	}
	if _, err := s.Update(context.Background(), Diary{ID: 1, DiaryDate: date}, 1, 42); err != ErrVersionConflict {
		t.Fatalf("stale update error = %v", err)
	}
	if _, err := s.Get(context.Background(), 2, 42); err != ErrDiaryNotFound {
		t.Fatalf("foreign diary error = %v", err)
	}
}
