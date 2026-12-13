package artists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrArtistNotFound  = errors.New("artist not found")
	ErrVersionConflict = errors.New("artist version conflict")
)

type Artist struct {
	ID        int
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]Artist, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Artist, error)
	Create(ctx context.Context, name string, ownerID int) (Artist, error)
	Update(ctx context.Context, id int, name string, version, ownerID int) (Artist, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Artist, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, created_at, updated_at, created_by, updated_by, version
		FROM artist
		WHERE created_by = ?
		ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list artists by owner: %w", err)
	}
	defer rows.Close()

	artists := make([]Artist, 0)
	for rows.Next() {
		artist, err := scanArtist(rows)
		if err != nil {
			return nil, fmt.Errorf("scan artist: %w", err)
		}
		artists = append(artists, artist)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate artists: %w", err)
	}
	return artists, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Artist, error) {
	artist, err := findArtist(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Artist{}, ErrArtistNotFound
	}
	if err != nil {
		return Artist{}, fmt.Errorf("find artist by ID and owner: %w", err)
	}
	return artist, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, ownerID int) (Artist, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Artist{}, fmt.Errorf("begin create artist: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO artist (name, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, ownerID, ownerID)
	if err != nil {
		return Artist{}, fmt.Errorf("insert artist: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Artist{}, fmt.Errorf("get inserted artist ID: %w", err)
	}
	artist, err := findArtist(ctx, tx, int(id), ownerID)
	if err != nil {
		return Artist{}, fmt.Errorf("load inserted artist: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Artist{}, fmt.Errorf("commit create artist: %w", err)
	}
	return artist, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, version, ownerID int) (Artist, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Artist{}, fmt.Errorf("begin update artist: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE artist
		SET name = ?, updated_at = CURRENT_TIMESTAMP(6),
		    updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, ownerID, id, ownerID, version)
	if err != nil {
		return Artist{}, fmt.Errorf("update artist: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Artist{}, fmt.Errorf("read updated artist count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM artist WHERE id = ? AND created_by = ?",
			id,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Artist{}, ErrArtistNotFound
		}
		if err != nil {
			return Artist{}, fmt.Errorf("check artist version: %w", err)
		}
		return Artist{}, ErrVersionConflict
	}
	artist, err := findArtist(ctx, tx, id, ownerID)
	if err != nil {
		return Artist{}, fmt.Errorf("load updated artist: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Artist{}, fmt.Errorf("commit update artist: %w", err)
	}
	return artist, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM artist WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete artist: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted artist count: %w", err)
	}
	if affected == 0 {
		return ErrArtistNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findArtist(ctx context.Context, queryer queryRower, id, ownerID int) (Artist, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, created_at, updated_at, created_by, updated_by, version
		FROM artist
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanArtist(row)
}

func scanArtist(row rowScanner) (Artist, error) {
	var artist Artist
	err := row.Scan(
		&artist.ID,
		&artist.Name,
		&artist.CreatedAt,
		&artist.UpdatedAt,
		&artist.CreatedBy,
		&artist.UpdatedBy,
		&artist.Version,
	)
	return artist, err
}
