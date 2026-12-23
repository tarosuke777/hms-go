package diaries

import (
	"errors"
	"time"
)

var ErrInvalidDiary = errors.New("invalid diary")

type Diary struct {
	ID            int
	DiaryDate     time.Time
	TodoPlan      *string
	TodoActual    *string
	FunPlan       *int
	FunActual     *int
	CommentPlan   *string
	CommentActual *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	CreatedBy     int
	UpdatedBy     int
	Version       int
}
