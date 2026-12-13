package authors

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrAuthorNotFound  = errors.New("author not found")
	ErrVersionConflict = errors.New("author version conflict")
)

type Author struct {
	ID        int
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]Author, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Author, error)
	Create(ctx context.Context, name string, ownerID int) (Author, error)
	Update(ctx context.Context, id int, name string, version, ownerID int) (Author, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Author, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, created_at, updated_at, created_by, updated_by, version
		FROM author
		WHERE created_by = ?
		ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list authors by owner: %w", err)
	}
	defer rows.Close()

	authors := make([]Author, 0)
	for rows.Next() {
		author, err := scanAuthor(rows)
		if err != nil {
			return nil, fmt.Errorf("scan author: %w", err)
		}
		authors = append(authors, author)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate authors: %w", err)
	}
	return authors, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Author, error) {
	author, err := findAuthor(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Author{}, ErrAuthorNotFound
	}
	if err != nil {
		return Author{}, fmt.Errorf("find author by ID and owner: %w", err)
	}
	return author, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, ownerID int) (Author, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Author{}, fmt.Errorf("begin create author: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO author (name, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, ownerID, ownerID)
	if err != nil {
		return Author{}, fmt.Errorf("insert author: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Author{}, fmt.Errorf("get inserted author ID: %w", err)
	}
	author, err := findAuthor(ctx, tx, int(id), ownerID)
	if err != nil {
		return Author{}, fmt.Errorf("load inserted author: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Author{}, fmt.Errorf("commit create author: %w", err)
	}
	return author, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, version, ownerID int) (Author, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Author{}, fmt.Errorf("begin update author: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE author
		SET name = ?, updated_at = CURRENT_TIMESTAMP(6),
		    updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, ownerID, id, ownerID, version)
	if err != nil {
		return Author{}, fmt.Errorf("update author: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Author{}, fmt.Errorf("read updated author count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM author WHERE id = ? AND created_by = ?",
			id,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Author{}, ErrAuthorNotFound
		}
		if err != nil {
			return Author{}, fmt.Errorf("check author version: %w", err)
		}
		return Author{}, ErrVersionConflict
	}
	author, err := findAuthor(ctx, tx, id, ownerID)
	if err != nil {
		return Author{}, fmt.Errorf("load updated author: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Author{}, fmt.Errorf("commit update author: %w", err)
	}
	return author, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM author WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete author: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted author count: %w", err)
	}
	if affected == 0 {
		return ErrAuthorNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findAuthor(ctx context.Context, queryer queryRower, id, ownerID int) (Author, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, created_at, updated_at, created_by, updated_by, version
		FROM author
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanAuthor(row)
}

func scanAuthor(row rowScanner) (Author, error) {
	var author Author
	err := row.Scan(
		&author.ID,
		&author.Name,
		&author.CreatedAt,
		&author.UpdatedAt,
		&author.CreatedBy,
		&author.UpdatedBy,
		&author.Version,
	)
	return author, err
}
