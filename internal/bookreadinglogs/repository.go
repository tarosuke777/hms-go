package bookreadinglogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrReadingLogNotFound = errors.New("book reading log not found")
	ErrBookNotFound       = errors.New("owned book not found")
	ErrVersionConflict    = errors.New("book reading log version conflict")
)

type ReadingLog struct {
	ID        int
	BookID    int
	ReadDate  time.Time
	Memo      *string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int, bookID *int) ([]ReadingLog, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (ReadingLog, error)
	Create(ctx context.Context, log ReadingLog, ownerID int) (ReadingLog, error)
	Update(ctx context.Context, log ReadingLog, version, ownerID int) (ReadingLog, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, bookID *int) ([]ReadingLog, error) {
	query := `
		SELECT l.id, l.book_id, l.read_date, l.memo,
		       l.created_at, l.updated_at, l.created_by, l.updated_by, l.version
		FROM book_reading_log l
		WHERE l.created_by = ?`
	args := []any{ownerID}
	if bookID != nil {
		query += " AND l.book_id = ?"
		args = append(args, *bookID)
	}
	query += " ORDER BY l.read_date DESC, l.id DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list book reading logs: %w", err)
	}
	defer rows.Close()

	logs := make([]ReadingLog, 0)
	for rows.Next() {
		log, err := scanReadingLog(rows)
		if err != nil {
			return nil, fmt.Errorf("scan book reading log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate book reading logs: %w", err)
	}
	return logs, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (ReadingLog, error) {
	log, err := findReadingLog(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ReadingLog{}, ErrReadingLogNotFound
	}
	if err != nil {
		return ReadingLog{}, fmt.Errorf("find book reading log: %w", err)
	}
	return log, nil
}

func (r *SQLRepository) Create(ctx context.Context, log ReadingLog, ownerID int) (ReadingLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("begin create book reading log: %w", err)
	}
	defer tx.Rollback()

	if err := r.checkOwnedBook(ctx, tx, log.BookID, ownerID); err != nil {
		return ReadingLog{}, err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO book_reading_log
			(book_id, read_date, memo, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		log.BookID, log.ReadDate, log.Memo, ownerID, ownerID)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("insert book reading log: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return ReadingLog{}, fmt.Errorf("get inserted book reading log ID: %w", err)
	}
	created, err := findReadingLog(ctx, tx, int(id), ownerID)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("load inserted book reading log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ReadingLog{}, fmt.Errorf("commit create book reading log: %w", err)
	}
	return created, nil
}

func (r *SQLRepository) Update(ctx context.Context, log ReadingLog, version, ownerID int) (ReadingLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("begin update book reading log: %w", err)
	}
	defer tx.Rollback()

	if err := r.checkOwnedBook(ctx, tx, log.BookID, ownerID); err != nil {
		return ReadingLog{}, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE book_reading_log
		SET book_id = ?, read_date = ?, memo = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		log.BookID, log.ReadDate, log.Memo, ownerID, log.ID, ownerID, version)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("update book reading log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ReadingLog{}, fmt.Errorf("read updated book reading log count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM book_reading_log WHERE id = ? AND created_by = ?",
			log.ID, ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ReadingLog{}, ErrReadingLogNotFound
		}
		if err != nil {
			return ReadingLog{}, fmt.Errorf("check book reading log version: %w", err)
		}
		return ReadingLog{}, ErrVersionConflict
	}
	updated, err := findReadingLog(ctx, tx, log.ID, ownerID)
	if err != nil {
		return ReadingLog{}, fmt.Errorf("load updated book reading log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ReadingLog{}, fmt.Errorf("commit update book reading log: %w", err)
	}
	return updated, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM book_reading_log WHERE id = ? AND created_by = ?",
		id, ownerID)
	if err != nil {
		return fmt.Errorf("delete book reading log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted book reading log count: %w", err)
	}
	if affected == 0 {
		return ErrReadingLogNotFound
	}
	return nil
}

func (r *SQLRepository) checkOwnedBook(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, bookID, ownerID int) error {
	var exists int
	err := queryer.QueryRowContext(ctx,
		"SELECT 1 FROM book WHERE id = ? AND created_by = ?",
		bookID, ownerID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookNotFound
	}
	if err != nil {
		return fmt.Errorf("check owned book: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findReadingLog(ctx context.Context, queryer queryRower, id, ownerID int) (ReadingLog, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, book_id, read_date, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM book_reading_log
		WHERE id = ? AND created_by = ?`,
		id, ownerID)
	return scanReadingLog(row)
}

func scanReadingLog(row rowScanner) (ReadingLog, error) {
	var log ReadingLog
	var memo sql.NullString
	if err := row.Scan(
		&log.ID,
		&log.BookID,
		&log.ReadDate,
		&memo,
		&log.CreatedAt,
		&log.UpdatedAt,
		&log.CreatedBy,
		&log.UpdatedBy,
		&log.Version,
	); err != nil {
		return ReadingLog{}, err
	}
	if memo.Valid {
		log.Memo = &memo.String
	}
	return log, nil
}
