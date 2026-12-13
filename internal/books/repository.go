package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrBookNotFound    = errors.New("book not found")
	ErrVersionConflict = errors.New("book version conflict")
)

type Genre string

const (
	GenreTechnical Genre = "TECHNICAL"
	GenreManga     Genre = "MANGA"
	GenreNovel     Genre = "NOVEL"
	GenrePhotoBook Genre = "PHOTO_BOOK"
	GenreOther     Genre = "OTHER"
)

type Book struct {
	ID        int
	Name      string
	AuthorID  *int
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
	ListByOwner(ctx context.Context, ownerID int, genreCode, authorID *int, isAdult *bool) ([]Book, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Book, error)
	Create(ctx context.Context, name string, authorID int, link, note *string, genreCode int, isAdult bool, ownerID int) (Book, error)
	Update(ctx context.Context, id int, name string, authorID int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Book, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, genreCode, authorID *int, isAdult *bool) ([]Book, error) {
	query := `
		SELECT id, name, author_id, link, note, genre, is_adult,
		       created_at, updated_at, created_by, updated_by, version
		FROM book
		WHERE created_by = ?`
	args := []any{ownerID}
	if genreCode != nil {
		query += " AND genre = ?"
		args = append(args, *genreCode)
	}
	if authorID != nil {
		query += " AND author_id = ?"
		args = append(args, *authorID)
	}
	if isAdult != nil {
		query += " AND is_adult = ?"
		args = append(args, *isAdult)
	}
	query += " ORDER BY id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list books by owner: %w", err)
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		book, err := scanBook(rows)
		if err != nil {
			return nil, fmt.Errorf("scan book: %w", err)
		}
		books = append(books, book)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate books: %w", err)
	}
	return books, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Book, error) {
	book, err := findBook(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Book{}, ErrBookNotFound
	}
	if err != nil {
		return Book{}, fmt.Errorf("find book by ID and owner: %w", err)
	}
	return book, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, authorID int, link, note *string, genreCode int, isAdult bool, ownerID int) (Book, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Book{}, fmt.Errorf("begin create book: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO book
			(name, author_id, link, note, genre, is_adult, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, authorID, link, note, genreCode, isAdult, ownerID, ownerID)
	if err != nil {
		return Book{}, fmt.Errorf("insert book: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Book{}, fmt.Errorf("get inserted book ID: %w", err)
	}
	book, err := findBook(ctx, tx, int(id), ownerID)
	if err != nil {
		return Book{}, fmt.Errorf("load inserted book: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Book{}, fmt.Errorf("commit create book: %w", err)
	}
	return book, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, authorID int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Book, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Book{}, fmt.Errorf("begin update book: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE book
		SET name = ?, author_id = ?, link = ?, note = ?, genre = ?, is_adult = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, authorID, link, note, genreCode, isAdult, ownerID, id, ownerID, version)
	if err != nil {
		return Book{}, fmt.Errorf("update book: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Book{}, fmt.Errorf("read updated book count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM book WHERE id = ? AND created_by = ?",
			id,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Book{}, ErrBookNotFound
		}
		if err != nil {
			return Book{}, fmt.Errorf("check book version: %w", err)
		}
		return Book{}, ErrVersionConflict
	}
	book, err := findBook(ctx, tx, id, ownerID)
	if err != nil {
		return Book{}, fmt.Errorf("load updated book: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Book{}, fmt.Errorf("commit update book: %w", err)
	}
	return book, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM book WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete book: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted book count: %w", err)
	}
	if affected == 0 {
		return ErrBookNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findBook(ctx context.Context, queryer queryRower, id, ownerID int) (Book, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, author_id, link, note, genre, is_adult,
		       created_at, updated_at, created_by, updated_by, version
		FROM book
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanBook(row)
}

func scanBook(row rowScanner) (Book, error) {
	var book Book
	var authorID sql.NullInt64
	var link, note sql.NullString
	var genreCode int
	err := row.Scan(
		&book.ID,
		&book.Name,
		&authorID,
		&link,
		&note,
		&genreCode,
		&book.IsAdult,
		&book.CreatedAt,
		&book.UpdatedAt,
		&book.CreatedBy,
		&book.UpdatedBy,
		&book.Version,
	)
	if err != nil {
		return Book{}, err
	}
	if authorID.Valid {
		value := int(authorID.Int64)
		book.AuthorID = &value
	}
	if link.Valid {
		book.Link = &link.String
	}
	if note.Valid {
		book.Note = &note.String
	}
	genre, ok := genreFromCode(genreCode)
	if !ok {
		return Book{}, fmt.Errorf("unknown book genre code %d", genreCode)
	}
	book.Genre = genre
	return book, nil
}

func genreCode(genre Genre) (int, bool) {
	switch genre {
	case GenreTechnical:
		return 1, true
	case GenreManga:
		return 2, true
	case GenreNovel:
		return 3, true
	case GenrePhotoBook:
		return 4, true
	case GenreOther:
		return 99, true
	default:
		return 0, false
	}
}

func genreFromCode(code int) (Genre, bool) {
	switch code {
	case 1:
		return GenreTechnical, true
	case 2:
		return GenreManga, true
	case 3:
		return GenreNovel, true
	case 4:
		return GenrePhotoBook, true
	case 99:
		return GenreOther, true
	default:
		return "", false
	}
}
