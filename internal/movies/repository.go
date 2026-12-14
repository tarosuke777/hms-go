package movies

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrMovieNotFound   = errors.New("movie not found")
	ErrVersionConflict = errors.New("movie version conflict")
	ErrCastNotFound    = errors.New("cast not found")
)

type Genre int

const (
	GenreReal  Genre = 1
	GenreAnime Genre = 2
	GenreOther Genre = 99
)

type Movie struct {
	ID        int
	Name      string
	CastID    *int
	Link      *string
	Note      *string
	Genre     Genre
	IsAdult   bool
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int, castID, genreCode *int, isAdult *bool) ([]Movie, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Movie, error)
	Create(ctx context.Context, name string, castID *int, link, note *string, genreCode int, isAdult bool, ownerID int) (Movie, error)
	Update(ctx context.Context, id int, name string, castID *int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Movie, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, castID, genreCode *int, isAdult *bool) ([]Movie, error) {
	query := `
		SELECT id, name, cast_id, link, note, genre, is_adult,
		       created_at, updated_at, created_by, updated_by, version
		FROM movie
		WHERE created_by = ?`
	args := []any{ownerID}
	if castID != nil {
		query += " AND cast_id = ?"
		args = append(args, *castID)
	}
	if genreCode != nil {
		query += " AND genre = ?"
		args = append(args, *genreCode)
	}
	if isAdult != nil {
		query += " AND is_adult = ?"
		args = append(args, *isAdult)
	}
	query += " ORDER BY id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list movies by owner: %w", err)
	}
	defer rows.Close()

	items := make([]Movie, 0)
	for rows.Next() {
		item, err := scanMovie(rows)
		if err != nil {
			return nil, fmt.Errorf("scan movie: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate movies: %w", err)
	}
	return items, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Movie, error) {
	item, err := findMovie(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Movie{}, ErrMovieNotFound
	}
	if err != nil {
		return Movie{}, fmt.Errorf("find movie by ID and owner: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, castID *int, link, note *string, genreCode int, isAdult bool, ownerID int) (Movie, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Movie{}, fmt.Errorf("begin create movie: %w", err)
	}
	defer tx.Rollback()

	if err := checkCastOwner(ctx, tx, castID, ownerID); err != nil {
		return Movie{}, err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO movie
			(name, cast_id, link, note, genre, is_adult, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, castID, link, note, genreCode, isAdult, ownerID, ownerID)
	if err != nil {
		return Movie{}, fmt.Errorf("insert movie: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Movie{}, fmt.Errorf("get inserted movie ID: %w", err)
	}
	item, err := findMovie(ctx, tx, int(id), ownerID)
	if err != nil {
		return Movie{}, fmt.Errorf("load inserted movie: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Movie{}, fmt.Errorf("commit create movie: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, castID *int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Movie, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Movie{}, fmt.Errorf("begin update movie: %w", err)
	}
	defer tx.Rollback()

	if err := checkCastOwner(ctx, tx, castID, ownerID); err != nil {
		return Movie{}, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE movie
		SET name = ?, cast_id = ?, link = ?, note = ?, genre = ?, is_adult = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, castID, link, note, genreCode, isAdult, ownerID, id, ownerID, version)
	if err != nil {
		return Movie{}, fmt.Errorf("update movie: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Movie{}, fmt.Errorf("read updated movie count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM movie WHERE id = ? AND created_by = ?", id, ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Movie{}, ErrMovieNotFound
		}
		if err != nil {
			return Movie{}, fmt.Errorf("check movie version: %w", err)
		}
		return Movie{}, ErrVersionConflict
	}
	item, err := findMovie(ctx, tx, id, ownerID)
	if err != nil {
		return Movie{}, fmt.Errorf("load updated movie: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Movie{}, fmt.Errorf("commit update movie: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM movie WHERE id = ? AND created_by = ?", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete movie: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted movie count: %w", err)
	}
	if affected == 0 {
		return ErrMovieNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func checkCastOwner(ctx context.Context, queryer queryRower, castID *int, ownerID int) error {
	if castID == nil {
		return nil
	}
	var exists int
	err := queryer.QueryRowContext(ctx,
		"SELECT id FROM casts WHERE id = ? AND created_by = ?", *castID, ownerID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCastNotFound
	}
	if err != nil {
		return fmt.Errorf("check movie cast ownership: %w", err)
	}
	return nil
}

func findMovie(ctx context.Context, queryer queryRower, id, ownerID int) (Movie, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, cast_id, link, note, genre, is_adult,
		       created_at, updated_at, created_by, updated_by, version
		FROM movie
		WHERE id = ? AND created_by = ?`, id, ownerID)
	return scanMovie(row)
}

func scanMovie(row rowScanner) (Movie, error) {
	var item Movie
	var castID sql.NullInt64
	var link, note sql.NullString
	var genreCode int
	err := row.Scan(
		&item.ID, &item.Name, &castID, &link, &note, &genreCode, &item.IsAdult,
		&item.CreatedAt, &item.UpdatedAt, &item.CreatedBy, &item.UpdatedBy, &item.Version,
	)
	if err != nil {
		return Movie{}, err
	}
	if castID.Valid {
		value := int(castID.Int64)
		item.CastID = &value
	}
	if link.Valid {
		item.Link = &link.String
	}
	if note.Valid {
		item.Note = &note.String
	}
	if !isValidGenre(Genre(genreCode)) {
		return Movie{}, fmt.Errorf("unknown movie genre code %d", genreCode)
	}
	item.Genre = Genre(genreCode)
	return item, nil
}

func isValidGenre(genre Genre) bool {
	switch genre {
	case GenreReal, GenreAnime, GenreOther:
		return true
	default:
		return false
	}
}
