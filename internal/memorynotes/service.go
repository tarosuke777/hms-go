package memorynotes

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid memory note")
	ErrNotFound = errors.New("memory note not found")
	ErrConflict = errors.New("memory note version conflict")
)

const (
	KindRecall  = "RECALL"
	KindImagine = "IMAGINE"
)

type Service struct{ r Repository }

func NewService(r Repository) *Service { return &Service{r} }

func (s *Service) List(c context.Context, u int, kind string) ([]MemoryNote, error) {
	if u <= 0 || (kind != "" && !isValidKind(kind)) {
		return nil, ErrInvalid
	}
	return s.r.List(c, u, kind)
}

func (s *Service) Get(c context.Context, id, u int) (MemoryNote, error) {
	if id <= 0 || u <= 0 {
		return MemoryNote{}, ErrInvalid
	}
	return s.r.Get(c, id, u)
}

func (s *Service) Save(c context.Context, note MemoryNote, u int) (MemoryNote, error) {
	if u <= 0 ||
		!isValidKind(note.Kind) ||
		strings.TrimSpace(note.Title) == "" ||
		utf8.RuneCountInString(note.Title) > 120 ||
		strings.TrimSpace(note.Body) == "" ||
		note.Version < 0 {
		return MemoryNote{}, ErrInvalid
	}
	if note.Cue != nil && utf8.RuneCountInString(*note.Cue) > 255 {
		return MemoryNote{}, ErrInvalid
	}
	return s.r.Save(c, note, u)
}

func (s *Service) Delete(c context.Context, id, u int) error {
	if id <= 0 || u <= 0 {
		return ErrInvalid
	}
	return s.r.Delete(c, id, u)
}

func isValidKind(value string) bool {
	switch value {
	case KindRecall, KindImagine:
		return true
	default:
		return false
	}
}
