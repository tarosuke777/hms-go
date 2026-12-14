package casts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrCastNotFound    = errors.New("cast not found")
	ErrVersionConflict = errors.New("cast version conflict")
)

type Cast struct {
	ID        int
	Name      string
	Link      *string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]Cast, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Cast, error)
	Create(ctx context.Context, name string, link *string, ownerID int) (Cast, error)
	Update(ctx context.Context, id int, name string, link *string, version, ownerID int) (Cast, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Cast, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, link, created_at, updated_at, created_by, updated_by, version
		FROM casts
		WHERE created_by = ?
		ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list casts by owner: %w", err)
	}
	defer rows.Close()

	items := make([]Cast, 0)
	for rows.Next() {
		item, err := scanCast(rows)
		if err != nil {
			return nil, fmt.Errorf("scan cast: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate casts: %w", err)
	}
	return items, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Cast, error) {
	item, err := findCast(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Cast{}, ErrCastNotFound
	}
	if err != nil {
		return Cast{}, fmt.Errorf("find cast by ID and owner: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, link *string, ownerID int) (Cast, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Cast{}, fmt.Errorf("begin create cast: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO casts (name, link, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, link, ownerID, ownerID)
	if err != nil {
		return Cast{}, fmt.Errorf("insert cast: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Cast{}, fmt.Errorf("get inserted cast ID: %w", err)
	}
	item, err := findCast(ctx, tx, int(id), ownerID)
	if err != nil {
		return Cast{}, fmt.Errorf("load inserted cast: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Cast{}, fmt.Errorf("commit create cast: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, link *string, version, ownerID int) (Cast, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Cast{}, fmt.Errorf("begin update cast: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE casts
		SET name = ?, link = ?, updated_at = CURRENT_TIMESTAMP(6),
		    updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, link, ownerID, id, ownerID, version)
	if err != nil {
		return Cast{}, fmt.Errorf("update cast: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Cast{}, fmt.Errorf("read updated cast count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM casts WHERE id = ? AND created_by = ?", id, ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Cast{}, ErrCastNotFound
		}
		if err != nil {
			return Cast{}, fmt.Errorf("check cast version: %w", err)
		}
		return Cast{}, ErrVersionConflict
	}
	item, err := findCast(ctx, tx, id, ownerID)
	if err != nil {
		return Cast{}, fmt.Errorf("load updated cast: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Cast{}, fmt.Errorf("commit update cast: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM casts WHERE id = ? AND created_by = ?", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete cast: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted cast count: %w", err)
	}
	if affected == 0 {
		return ErrCastNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findCast(ctx context.Context, queryer queryRower, id, ownerID int) (Cast, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, link, created_at, updated_at, created_by, updated_by, version
		FROM casts
		WHERE id = ? AND created_by = ?`, id, ownerID)
	return scanCast(row)
}

func scanCast(row rowScanner) (Cast, error) {
	var item Cast
	var link sql.NullString
	err := row.Scan(
		&item.ID, &item.Name, &link, &item.CreatedAt, &item.UpdatedAt,
		&item.CreatedBy, &item.UpdatedBy, &item.Version,
	)
	if err != nil {
		return Cast{}, err
	}
	if link.Valid {
		item.Link = &link.String
	}
	return item, nil
}
