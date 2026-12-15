package activitylogs

import (
	"context"
	"errors"
	"time"
)

const (
	TargetTypeBook      = "BOOK"
	TargetTypeVideo     = "VIDEO"
	TargetTypeGameVideo = "GAME_VIDEO"
)

var ErrInvalidActivityLog = errors.New("invalid activity log")

type TargetTypeInfo struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

func TargetTypes() []TargetTypeInfo {
	return []TargetTypeInfo{
		{Code: TargetTypeBook, Label: "書籍"},
		{Code: TargetTypeVideo, Label: "動画"},
		{Code: TargetTypeGameVideo, Label: "ゲーム動画"},
	}
}

func NormalizeLegacyValue(value string) string {
	if value == "MOVIE" {
		return TargetTypeVideo
	}
	return value
}

func normalizeLegacyType(log ActivityLog) ActivityLog {
	log.TargetType = NormalizeLegacyValue(log.TargetType)
	return log
}

type Service struct {
	repository  Repository
	targetCheck []TargetChecker
}

func NewService(repository Repository, targetCheckers ...TargetChecker) *Service {
	return &Service{repository: repository, targetCheck: targetCheckers}
}

func (s *Service) List(ctx context.Context, ownerID int) ([]ActivityLog, error) {
	if ownerID <= 0 {
		return nil, ErrInvalidActivityLog
	}
	return s.repository.ListByOwner(ctx, ownerID)
}

func (s *Service) Get(ctx context.Context, id, ownerID int) (ActivityLog, error) {
	if id <= 0 || ownerID <= 0 {
		return ActivityLog{}, ErrInvalidActivityLog
	}
	return s.repository.FindByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) Create(ctx context.Context, log ActivityLog, ownerID int) (ActivityLog, error) {
	if err := s.validate(ctx, log, ownerID); err != nil {
		return ActivityLog{}, err
	}
	log.TargetType = NormalizeLegacyValue(log.TargetType)
	return s.repository.Create(ctx, log, ownerID)
}

func (s *Service) Update(ctx context.Context, log ActivityLog, version, ownerID int) (ActivityLog, error) {
	if log.ID <= 0 || version < 0 {
		return ActivityLog{}, ErrInvalidActivityLog
	}
	if err := s.validate(ctx, log, ownerID); err != nil {
		return ActivityLog{}, err
	}
	log.TargetType = NormalizeLegacyValue(log.TargetType)
	return s.repository.Update(ctx, log, version, ownerID)
}

func (s *Service) Delete(ctx context.Context, id, ownerID int) error {
	if id <= 0 || ownerID <= 0 {
		return ErrInvalidActivityLog
	}
	return s.repository.DeleteByIDAndOwner(ctx, id, ownerID)
}

func (s *Service) validate(ctx context.Context, log ActivityLog, ownerID int) error {
	if ownerID <= 0 || log.ActivityDate.IsZero() || log.TargetID <= 0 {
		return ErrInvalidActivityLog
	}
	log.TargetType = NormalizeLegacyValue(log.TargetType)
	switch log.TargetType {
	case TargetTypeBook, TargetTypeVideo, TargetTypeGameVideo:
	default:
		return ErrInvalidActivityLog
	}
	for _, checker := range s.targetCheck {
		exists, err := checker.TargetExists(ctx, log.TargetType, log.TargetID, ownerID)
		if err != nil {
			return err
		}
		if !exists {
			return ErrInvalidActivityLog
		}
	}
	return nil
}

func ParseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, ErrInvalidActivityLog
	}
	return date, nil
}
