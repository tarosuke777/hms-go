package codinglogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Repository interface {
	List(context.Context, int) ([]CodingLog, error)
	Get(context.Context, int, int) (CodingLog, error)
	Create(context.Context, CodingLog, int) (CodingLog, error)
	Update(context.Context, CodingLog, int, int) (CodingLog, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) List(ctx context.Context, owner int) ([]CodingLog, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version FROM coding_log WHERE created_by = ? ORDER BY solved_date DESC, id DESC`, owner)
	if err != nil {
		return nil, fmt.Errorf("list coding logs: %w", err)
	}
	defer rows.Close()
	logs := make([]CodingLog, 0)
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}
func (r *SQLRepository) Get(ctx context.Context, id, owner int) (CodingLog, error) {
	v, err := scan(r.db.QueryRowContext(ctx, `SELECT id, problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version FROM coding_log WHERE id = ? AND created_by = ?`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return CodingLog{}, ErrNotFound
	}
	if err != nil {
		return CodingLog{}, fmt.Errorf("get coding log: %w", err)
	}
	return v, nil
}
func (r *SQLRepository) Create(ctx context.Context, v CodingLog, owner int) (CodingLog, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO coding_log (problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version) VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`, v.ProblemURL, v.SolvedDate, v.Memo, owner, owner)
	if err != nil {
		return CodingLog{}, fmt.Errorf("insert coding log: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return CodingLog{}, err
	}
	return r.Get(ctx, int(id), owner)
}
func (r *SQLRepository) Update(ctx context.Context, v CodingLog, version, owner int) (CodingLog, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE coding_log SET problem_url = ?, solved_date = ?, memo = ?, updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1 WHERE id = ? AND created_by = ? AND version = ?`, v.ProblemURL, v.SolvedDate, v.Memo, owner, v.ID, owner, version)
	if err != nil {
		return CodingLog{}, fmt.Errorf("update coding log: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return CodingLog{}, err
	}
	if n == 0 {
		_, err := r.Get(ctx, v.ID, owner)
		if errors.Is(err, ErrNotFound) {
			return CodingLog{}, ErrNotFound
		}
		if err != nil {
			return CodingLog{}, err
		}
		return CodingLog{}, ErrVersionConflict
	}
	return r.Get(ctx, v.ID, owner)
}
func (r *SQLRepository) Delete(ctx context.Context, id, owner int) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM coding_log WHERE id = ? AND created_by = ?`, id, owner)
	if err != nil {
		return fmt.Errorf("delete coding log: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (CodingLog, error) {
	var v CodingLog
	var memo sql.NullString
	err := row.Scan(&v.ID, &v.ProblemURL, &v.SolvedDate, &memo, &v.CreatedAt, &v.UpdatedAt, &v.CreatedBy, &v.UpdatedBy, &v.Version)
	if memo.Valid {
		v.Memo = &memo.String
	}
	return v, err
}
