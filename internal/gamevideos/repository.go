package gamevideos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrGameVideoNotFound = errors.New("game video not found")

type GameVideo struct {
	ID        int64
	Title     string
	Name      *string
	FileName  string
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

type Repository interface {
	List(ctx context.Context, title, name *string, offset int64, limit int) ([]GameVideo, int64, error)
	ListTitles(ctx context.Context) ([]string, error)
	ListNames(ctx context.Context, title *string) ([]string, error)
	ListAllByTitleAndID(ctx context.Context) ([]GameVideo, error)
	FindByID(ctx context.Context, id int64) (GameVideo, error)
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) List(ctx context.Context, title, name *string, offset int64, limit int) ([]GameVideo, int64, error) {
	var total int64
	where, args := videoFilters(title, name)
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM v_game_videos"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count game videos: %w", err)
	}

	queryArgs := append(append([]any(nil), args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, name, file_name, created_at, updated_at
		FROM v_game_videos`+where+`
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list game videos: %w", err)
	}
	defer rows.Close()

	items := make([]GameVideo, 0)
	for rows.Next() {
		item, err := scanGameVideo(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan game video: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate game videos: %w", err)
	}
	return items, total, nil
}

func (r *SQLRepository) ListTitles(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT title
		FROM v_game_videos
		ORDER BY title`)
	if err != nil {
		return nil, fmt.Errorf("list game video titles: %w", err)
	}
	defer rows.Close()
	return scanStrings(rows, "game video titles")
}

func (r *SQLRepository) ListNames(ctx context.Context, title *string) ([]string, error) {
	query := `
		SELECT DISTINCT name
		FROM v_game_videos
		WHERE name IS NOT NULL AND name <> ''`
	args := make([]any, 0, 1)
	if title != nil {
		query += " AND title = ?"
		args = append(args, *title)
	}
	query += " ORDER BY name"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list game video names: %w", err)
	}
	defer rows.Close()
	return scanStrings(rows, "game video names")
}

func (r *SQLRepository) ListAllByTitleAndID(ctx context.Context) ([]GameVideo, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, name, file_name, created_at, updated_at
		FROM v_game_videos
		ORDER BY title ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list game videos by title and ID: %w", err)
	}
	defer rows.Close()
	items := make([]GameVideo, 0)
	for rows.Next() {
		item, err := scanGameVideo(rows)
		if err != nil {
			return nil, fmt.Errorf("scan game video: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate game videos: %w", err)
	}
	return items, nil
}

func (r *SQLRepository) FindByID(ctx context.Context, id int64) (GameVideo, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, title, name, file_name, created_at, updated_at
		FROM v_game_videos
		WHERE id = ?`, id)
	item, err := scanGameVideo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return GameVideo{}, ErrGameVideoNotFound
	}
	if err != nil {
		return GameVideo{}, fmt.Errorf("find game video by ID: %w", err)
	}
	return item, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanGameVideo(row rowScanner) (GameVideo, error) {
	var item GameVideo
	var name sql.NullString
	var createdAt, updatedAt sql.NullTime
	if err := row.Scan(
		&item.ID, &item.Title, &name, &item.FileName, &createdAt, &updatedAt,
	); err != nil {
		return GameVideo{}, err
	}
	if name.Valid {
		item.Name = &name.String
	}
	if createdAt.Valid {
		item.CreatedAt = &createdAt.Time
	}
	if updatedAt.Valid {
		item.UpdatedAt = &updatedAt.Time
	}
	return item, nil
}

func scanStrings(rows *sql.Rows, description string) ([]string, error) {
	result := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, fmt.Errorf("scan %s: %w", description, err)
		}
		result = append(result, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s: %w", description, err)
	}
	return result, nil
}

func videoFilters(title, name *string) (string, []any) {
	var conditions []string
	args := make([]any, 0, 2)
	if title != nil {
		conditions = append(conditions, "title = ?")
		args = append(args, *title)
	}
	if name != nil {
		conditions = append(conditions, "name = ?")
		args = append(args, *name)
	}
	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}
