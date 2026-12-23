package diaries

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

var (
	ErrDiaryNotFound   = errors.New("diary not found")
	ErrVersionConflict = errors.New("diary version conflict")
)

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

const diaryColumns = "diary_id, diary_date, todo_plan, todo_actual, fun_plan, fun_actual, comment_plan, comment_actual, created_at, updated_at, created_by, updated_by, version"

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Diary, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+diaryColumns+" FROM diary WHERE created_by = ? ORDER BY diary_date DESC, diary_id DESC", ownerID)
	if err != nil {
		return nil, fmt.Errorf("list diaries: %w", err)
	}
	defer rows.Close()
	items := make([]Diary, 0)
	for rows.Next() {
		d, err := scanDiary(rows)
		if err != nil {
			return nil, fmt.Errorf("scan diary: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate diaries: %w", err)
	}
	return items, nil
}
func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Diary, error) {
	return findDiary(ctx, r.db, id, ownerID)
}
func (r *SQLRepository) Create(ctx context.Context, d Diary, ownerID int) (Diary, error) {
	result, err := r.db.ExecContext(ctx, `INSERT INTO diary (diary_date,todo_plan,todo_actual,fun_plan,fun_actual,comment_plan,comment_actual,created_at,updated_at,created_by,updated_by,version) VALUES (?,?,?,?,?,?,?,CURRENT_TIMESTAMP(6),CURRENT_TIMESTAMP(6),?,?,0)`, d.DiaryDate, d.TodoPlan, d.TodoActual, d.FunPlan, d.FunActual, d.CommentPlan, d.CommentActual, ownerID, ownerID)
	if err != nil {
		return Diary{}, fmt.Errorf("insert diary: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Diary{}, fmt.Errorf("get inserted diary ID: %w", err)
	}
	return findDiary(ctx, r.db, int(id), ownerID)
}
func (r *SQLRepository) Update(ctx context.Context, d Diary, version, ownerID int) (Diary, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE diary SET diary_date=?,todo_plan=?,todo_actual=?,fun_plan=?,fun_actual=?,comment_plan=?,comment_actual=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE diary_id=? AND created_by=? AND version=?`, d.DiaryDate, d.TodoPlan, d.TodoActual, d.FunPlan, d.FunActual, d.CommentPlan, d.CommentActual, ownerID, d.ID, ownerID, version)
	if err != nil {
		return Diary{}, fmt.Errorf("update diary: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return Diary{}, fmt.Errorf("read updated diary count: %w", err)
	}
	if count == 0 {
		var current int
		err := r.db.QueryRowContext(ctx, "SELECT version FROM diary WHERE diary_id=? AND created_by=?", d.ID, ownerID).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			return Diary{}, ErrDiaryNotFound
		}
		if err != nil {
			return Diary{}, fmt.Errorf("check diary version: %w", err)
		}
		return Diary{}, ErrVersionConflict
	}
	return findDiary(ctx, r.db, d.ID, ownerID)
}
func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM diary WHERE diary_id=? AND created_by=?", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete diary: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted diary count: %w", err)
	}
	if count == 0 {
		return ErrDiaryNotFound
	}
	return nil
}

type scanner interface{ Scan(...any) error }
type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func findDiary(ctx context.Context, q queryer, id, ownerID int) (Diary, error) {
	d, err := scanDiary(q.QueryRowContext(ctx, "SELECT "+diaryColumns+" FROM diary WHERE diary_id=? AND created_by=?", id, ownerID))
	if errors.Is(err, sql.ErrNoRows) {
		return Diary{}, ErrDiaryNotFound
	}
	if err != nil {
		return Diary{}, fmt.Errorf("find diary by ID and owner: %w", err)
	}
	return d, nil
}
func scanDiary(row scanner) (Diary, error) {
	var d Diary
	var date time.Time
	var todoPlan, todoActual, commentPlan, commentActual sql.NullString
	var funPlan, funActual sql.NullInt64
	err := row.Scan(&d.ID, &date, &todoPlan, &todoActual, &funPlan, &funActual, &commentPlan, &commentActual, &d.CreatedAt, &d.UpdatedAt, &d.CreatedBy, &d.UpdatedBy, &d.Version)
	if err != nil {
		return Diary{}, err
	}
	d.DiaryDate = date
	if todoPlan.Valid {
		d.TodoPlan = &todoPlan.String
	}
	if todoActual.Valid {
		d.TodoActual = &todoActual.String
	}
	if commentPlan.Valid {
		d.CommentPlan = &commentPlan.String
	}
	if commentActual.Valid {
		d.CommentActual = &commentActual.String
	}
	if funPlan.Valid {
		n := int(funPlan.Int64)
		d.FunPlan = &n
	}
	if funActual.Valid {
		n := int(funActual.Int64)
		d.FunActual = &n
	}
	return d, nil
}
