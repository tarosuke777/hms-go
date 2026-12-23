package codinglogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]CodingLog, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (CodingLog, error)
	Create(ctx context.Context, log CodingLog, ownerID int) (CodingLog, error)
	Update(ctx context.Context, log CodingLog, version, ownerID int) (CodingLog, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

var (
	ErrCodingLogNotFound = errors.New("coding log not found")
	ErrVersionConflict   = errors.New("coding log version conflict")
)

type CodingLog struct {
	ID         int
	ProblemURL string
	SolvedDate time.Time
	Memo       *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CreatedBy  int
	UpdatedBy  int
	Version    int
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]CodingLog, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, problem_url, solved_date, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM coding_log
		WHERE created_by = ?
		ORDER BY solved_date DESC, id DESC`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list coding logs: %w", err)
	}
	defer rows.Close()
	logs := make([]CodingLog, 0)
	for rows.Next() {
		log, err := scanCodingLog(rows)
		if err != nil {
			return nil, fmt.Errorf("scan coding log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate coding logs: %w", err)
	}
	return logs, nil
}
func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (CodingLog, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, problem_url, solved_date, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM coding_log
		WHERE id = ? AND created_by = ?`, id, ownerID)
	log, err := scanCodingLog(row)
	if errors.Is(err, sql.ErrNoRows) {
		return CodingLog{}, ErrCodingLogNotFound
	}
	if err != nil {
		return CodingLog{}, fmt.Errorf("find coding log by ID and owner: %w", err)
	}
	return log, nil
}
func (r *SQLRepository) Create(ctx context.Context, log CodingLog, ownerID int) (CodingLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CodingLog{}, fmt.Errorf("begin create coding log: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO coding_log
			(problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		log.ProblemURL, log.SolvedDate, log.Memo, ownerID, ownerID)
	if err != nil {
		return CodingLog{}, fmt.Errorf("insert coding log: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return CodingLog{}, fmt.Errorf("get inserted coding log ID: %w", err)
	}
	created, err := findCodingLog(ctx, tx, int(id), ownerID)
	if err != nil {
		return CodingLog{}, fmt.Errorf("load inserted coding log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CodingLog{}, fmt.Errorf("commit create coding log: %w", err)
	}
	return created, nil
}
func (r *SQLRepository) Update(ctx context.Context, log CodingLog, version, ownerID int) (CodingLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CodingLog{}, fmt.Errorf("begin update coding log: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE coding_log
		SET problem_url = ?, solved_date = ?, memo = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		log.ProblemURL, log.SolvedDate, log.Memo, ownerID, log.ID, ownerID, version)
	if err != nil {
		return CodingLog{}, fmt.Errorf("update coding log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return CodingLog{}, fmt.Errorf("read updated coding log count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM coding_log WHERE id = ? AND created_by = ?",
			log.ID,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return CodingLog{}, ErrCodingLogNotFound
		}
		if err != nil {
			return CodingLog{}, fmt.Errorf("check coding log version: %w", err)
		}
		return CodingLog{}, ErrVersionConflict
	}
	updated, err := findCodingLog(ctx, tx, log.ID, ownerID)
	if err != nil {
		return CodingLog{}, fmt.Errorf("load updated coding log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CodingLog{}, fmt.Errorf("commit update coding log: %w", err)
	}
	return updated, nil
}
func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM coding_log WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete coding log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted coding log count: %w", err)
	}
	if affected == 0 {
		return ErrCodingLogNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findCodingLog(ctx context.Context, queryer queryRower, id, ownerID int) (CodingLog, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, problem_url, solved_date, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM coding_log
		WHERE id = ? AND created_by = ?`, id, ownerID)
	return scanCodingLog(row)
}

func scanCodingLog(row rowScanner) (CodingLog, error) {
	var log CodingLog
	var memo sql.NullString
	err := row.Scan(
		&log.ID,
		&log.ProblemURL,
		&log.SolvedDate,
		&memo,
		&log.CreatedAt,
		&log.UpdatedAt,
		&log.CreatedBy,
		&log.UpdatedBy,
		&log.Version,
	)
	if err != nil {
		return CodingLog{}, err
	}
	if memo.Valid {
		log.Memo = &memo.String
	}
	return log, nil
}
