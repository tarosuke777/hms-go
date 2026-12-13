package music

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrMusicNotFound   = errors.New("music not found")
	ErrVersionConflict = errors.New("music version conflict")
)

type Music struct {
	ID        int
	Name      string
	ArtistID  *int
	Link      *string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int, artistID *int) ([]Music, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Music, error)
	Create(ctx context.Context, name string, artistID *int, link string, ownerID int) (Music, error)
	Update(ctx context.Context, id int, name string, artistID *int, link string, version, ownerID int) (Music, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, artistID *int) ([]Music, error) {
	query := `
		SELECT id, name, artist_id, link, created_at, updated_at, created_by, updated_by, version
		FROM music
		WHERE created_by = ?`
	args := []any{ownerID}
	if artistID != nil {
		query += " AND artist_id = ?"
		args = append(args, *artistID)
	}
	query += " ORDER BY id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list music by owner: %w", err)
	}
	defer rows.Close()

	musicList := make([]Music, 0)
	for rows.Next() {
		item, err := scanMusic(rows)
		if err != nil {
			return nil, fmt.Errorf("scan music: %w", err)
		}
		musicList = append(musicList, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate music: %w", err)
	}
	return musicList, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Music, error) {
	item, err := findMusic(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Music{}, ErrMusicNotFound
	}
	if err != nil {
		return Music{}, fmt.Errorf("find music by ID and owner: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, artistID *int, link string, ownerID int) (Music, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Music{}, fmt.Errorf("begin create music: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO music (name, artist_id, link, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, artistID, nullableLink(link), ownerID, ownerID)
	if err != nil {
		return Music{}, fmt.Errorf("insert music: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Music{}, fmt.Errorf("get inserted music ID: %w", err)
	}
	item, err := findMusic(ctx, tx, int(id), ownerID)
	if err != nil {
		return Music{}, fmt.Errorf("load inserted music: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Music{}, fmt.Errorf("commit create music: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, artistID *int, link string, version, ownerID int) (Music, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Music{}, fmt.Errorf("begin update music: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE music
		SET name = ?, artist_id = COALESCE(?, artist_id), link = ?, updated_at = CURRENT_TIMESTAMP(6),
		    updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, artistID, nullableLink(link), ownerID, id, ownerID, version)
	if err != nil {
		return Music{}, fmt.Errorf("update music: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Music{}, fmt.Errorf("read updated music count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM music WHERE id = ? AND created_by = ?",
			id,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Music{}, ErrMusicNotFound
		}
		if err != nil {
			return Music{}, fmt.Errorf("check music version: %w", err)
		}
		return Music{}, ErrVersionConflict
	}
	item, err := findMusic(ctx, tx, id, ownerID)
	if err != nil {
		return Music{}, fmt.Errorf("load updated music: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Music{}, fmt.Errorf("commit update music: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM music WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete music: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted music count: %w", err)
	}
	if affected == 0 {
		return ErrMusicNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findMusic(ctx context.Context, queryer queryRower, id, ownerID int) (Music, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, artist_id, link, created_at, updated_at, created_by, updated_by, version
		FROM music
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanMusic(row)
}

func scanMusic(row rowScanner) (Music, error) {
	var item Music
	var artistID sql.NullInt64
	var link sql.NullString
	err := row.Scan(
		&item.ID,
		&item.Name,
		&artistID,
		&link,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.CreatedBy,
		&item.UpdatedBy,
		&item.Version,
	)
	if err != nil {
		return Music{}, err
	}
	if artistID.Valid {
		value := int(artistID.Int64)
		item.ArtistID = &value
	}
	if link.Valid {
		item.Link = &link.String
	}
	return item, nil
}

func nullableLink(link string) any {
	if link == "" {
		return nil
	}
	return link
}
