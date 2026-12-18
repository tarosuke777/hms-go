package tasks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrTaskNotFound    = errors.New("task not found")
	ErrVersionConflict = errors.New("task version conflict")
)

type Status int

const (
	StatusTodo      Status = 1
	StatusCompleted Status = 2
	StatusCancelled Status = 3
)

type Category int

const (
	CategoryImmediate Category = 1
	CategoryBacklog   Category = 2
)

type PriorityLevel int

const (
	PriorityHigh PriorityLevel = 1
	PriorityLow  PriorityLevel = 2
)

type Task struct {
	ID         int
	Name       *string
	Note       *string
	Status     Status
	Category   Category
	Importance *PriorityLevel
	Urgency    *PriorityLevel
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CreatedBy  int
	UpdatedBy  int
	Version    int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int, statusCode, categoryCode *int) ([]Task, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Task, error)
	Create(ctx context.Context, task Task, ownerID int) (Task, error)
	Update(ctx context.Context, task Task, version, ownerID int) (Task, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, statusCode, categoryCode *int) ([]Task, error) {
	query := `
		SELECT id, name, note, status, category, importance, urgency,
		       created_at, updated_at, created_by, updated_by, version
		FROM task
		WHERE created_by = ?`
	args := []any{ownerID}
	if statusCode != nil {
		query += " AND status = ?"
		args = append(args, *statusCode)
	}
	if categoryCode != nil {
		query += " AND category = ?"
		args = append(args, *categoryCode)
	}
	query += " ORDER BY id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks by owner: %w", err)
	}
	defer rows.Close()

	tasks := make([]Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Task, error) {
	task, err := findTask(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrTaskNotFound
	}
	if err != nil {
		return Task{}, fmt.Errorf("find task by ID and owner: %w", err)
	}
	return task, nil
}

func (r *SQLRepository) Create(ctx context.Context, task Task, ownerID int) (Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("begin create task: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO task
			(name, note, status, category, importance, urgency,
			 created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		task.Name, task.Note, task.Status, task.Category, task.Importance, task.Urgency, ownerID, ownerID)
	if err != nil {
		return Task{}, fmt.Errorf("insert task: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Task{}, fmt.Errorf("get inserted task ID: %w", err)
	}
	created, err := findTask(ctx, tx, int(id), ownerID)
	if err != nil {
		return Task{}, fmt.Errorf("load inserted task: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("commit create task: %w", err)
	}
	return created, nil
}

func (r *SQLRepository) Update(ctx context.Context, task Task, version, ownerID int) (Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("begin update task: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE task
		SET name = ?, note = ?, status = ?, category = ?, importance = ?, urgency = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		task.Name, task.Note, task.Status, task.Category, task.Importance, task.Urgency,
		ownerID, task.ID, ownerID, version)
	if err != nil {
		return Task{}, fmt.Errorf("update task: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Task{}, fmt.Errorf("read updated task count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM task WHERE id = ? AND created_by = ?",
			task.ID,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Task{}, ErrTaskNotFound
		}
		if err != nil {
			return Task{}, fmt.Errorf("check task version: %w", err)
		}
		return Task{}, ErrVersionConflict
	}
	updated, err := findTask(ctx, tx, task.ID, ownerID)
	if err != nil {
		return Task{}, fmt.Errorf("load updated task: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("commit update task: %w", err)
	}
	return updated, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM task WHERE id = ? AND created_by = ?", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted task count: %w", err)
	}
	if affected == 0 {
		return ErrTaskNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findTask(ctx context.Context, queryer queryRower, id, ownerID int) (Task, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, note, status, category, importance, urgency,
		       created_at, updated_at, created_by, updated_by, version
		FROM task
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanTask(row)
}

func scanTask(row rowScanner) (Task, error) {
	var task Task
	var name, note sql.NullString
	var statusCode, categoryCode int
	var importanceCode, urgencyCode sql.NullInt64
	err := row.Scan(
		&task.ID,
		&name,
		&note,
		&statusCode,
		&categoryCode,
		&importanceCode,
		&urgencyCode,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.CreatedBy,
		&task.UpdatedBy,
		&task.Version,
	)
	if err != nil {
		return Task{}, err
	}
	task.Name = nullableString(name)
	task.Note = nullableString(note)
	if !isValidStatus(Status(statusCode)) {
		return Task{}, fmt.Errorf("unknown task status code %d", statusCode)
	}
	if !isValidCategory(Category(categoryCode)) {
		return Task{}, fmt.Errorf("unknown task category code %d", categoryCode)
	}
	task.Status = Status(statusCode)
	task.Category = Category(categoryCode)
	if importanceCode.Valid {
		value := PriorityLevel(importanceCode.Int64)
		if !isValidPriority(value) {
			return Task{}, fmt.Errorf("unknown task importance code %d", importanceCode.Int64)
		}
		task.Importance = &value
	}
	if urgencyCode.Valid {
		value := PriorityLevel(urgencyCode.Int64)
		if !isValidPriority(value) {
			return Task{}, fmt.Errorf("unknown task urgency code %d", urgencyCode.Int64)
		}
		task.Urgency = &value
	}
	return task, nil
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func isValidStatus(status Status) bool {
	switch status {
	case StatusTodo, StatusCompleted, StatusCancelled:
		return true
	default:
		return false
	}
}

func isValidCategory(category Category) bool {
	switch category {
	case CategoryImmediate, CategoryBacklog:
		return true
	default:
		return false
	}
}

func isValidPriority(priority PriorityLevel) bool {
	switch priority {
	case PriorityHigh, PriorityLow:
		return true
	default:
		return false
	}
}
