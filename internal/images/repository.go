package images

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrImageNotFound   = errors.New("image not found")
	ErrVersionConflict = errors.New("image version conflict")
)

type Image struct {
	ID        int
	Genre     *string
	Name      *string
	FileName  string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	ListByOwner(context.Context, int, *string) ([]Image, error)
	FindByIDAndOwner(context.Context, int, int) (Image, error)
	Create(context.Context, string, *string, *string, int) (Image, error)
	Update(context.Context, int, *string, *string, int, int) (Image, error)
	DeleteByIDAndOwner(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int, genre *string) ([]Image, error) {
	query := `SELECT id, genre, name, file_name, created_at, updated_at, created_by, updated_by, version FROM images WHERE created_by = ?`
	args := []any{ownerID}
	if genre != nil {
		query += ` AND genre = ?`
		args = append(args, *genre)
	}
	query += ` ORDER BY id`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list images by owner: %w", err)
	}
	defer rows.Close()
	images := make([]Image, 0)
	for rows.Next() {
		item, err := scanImage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan image: %w", err)
		}
		images = append(images, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate images: %w", err)
	}
	return images, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Image, error) {
	item, err := findImage(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrImageNotFound
	}
	if err != nil {
		return Image{}, fmt.Errorf("find image by ID and owner: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Create(ctx context.Context, fileName string, genre *string, name *string, ownerID int) (Image, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Image{}, fmt.Errorf("begin create image: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO images (genre, name, file_name, created_at, updated_at, created_by, updated_by, version) VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`, genre, name, fileName, ownerID, ownerID)
	if err != nil {
		return Image{}, fmt.Errorf("insert image: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Image{}, fmt.Errorf("get inserted image ID: %w", err)
	}
	item, err := findImage(ctx, tx, int(id), ownerID)
	if err != nil {
		return Image{}, fmt.Errorf("load inserted image: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Image{}, fmt.Errorf("commit create image: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, genre, name *string, version, ownerID int) (Image, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Image{}, fmt.Errorf("begin update image: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE images SET genre = ?, name = ?, updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1 WHERE id = ? AND created_by = ? AND version = ?`, genre, name, ownerID, id, ownerID, version)
	if err != nil {
		return Image{}, fmt.Errorf("update image: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Image{}, fmt.Errorf("read updated image count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx, "SELECT version FROM images WHERE id = ? AND created_by = ?", id, ownerID).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Image{}, ErrImageNotFound
		}
		if err != nil {
			return Image{}, fmt.Errorf("check image version: %w", err)
		}
		return Image{}, ErrVersionConflict
	}
	item, err := findImage(ctx, tx, id, ownerID)
	if err != nil {
		return Image{}, fmt.Errorf("load updated image: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Image{}, fmt.Errorf("commit update image: %w", err)
	}
	return item, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM images WHERE id = ? AND created_by = ?", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted image count: %w", err)
	}
	if affected == 0 {
		return ErrImageNotFound
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }
type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func findImage(ctx context.Context, queryer queryRower, id, ownerID int) (Image, error) {
	return scanImage(queryer.QueryRowContext(ctx, `SELECT id, genre, name, file_name, created_at, updated_at, created_by, updated_by, version FROM images WHERE id = ? AND created_by = ?`, id, ownerID))
}
func scanImage(row rowScanner) (Image, error) {
	var item Image
	var genre, name sql.NullString
	err := row.Scan(&item.ID, &genre, &name, &item.FileName, &item.CreatedAt, &item.UpdatedAt, &item.CreatedBy, &item.UpdatedBy, &item.Version)
	if genre.Valid {
		item.Genre = &genre.String
	}
	if name.Valid {
		item.Name = &name.String
	}
	return item, err
}
