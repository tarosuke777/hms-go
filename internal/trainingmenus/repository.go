package trainingmenus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrMenuNotFound    = errors.New("training menu not found")
	ErrVersionConflict = errors.New("training menu version conflict")
)

type TrainingMenu struct {
	ID           int
	Name         string
	TargetAreaID *int
	Link         *string
	MaxWeight    *int
	MaxReps      *int
	MaxSets      *int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	CreatedBy    int
	UpdatedBy    int
	Version      int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]TrainingMenu, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (TrainingMenu, error)
	Create(ctx context.Context, menu TrainingMenu, ownerID int) (TrainingMenu, error)
	Update(ctx context.Context, menu TrainingMenu, version, ownerID int) (TrainingMenu, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]TrainingMenu, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, target_area_id, link, max_weight, max_reps, max_sets,
		       created_at, updated_at, created_by, updated_by, version
		FROM training_menu
		WHERE created_by = ?
		ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list training menus by owner: %w", err)
	}
	defer rows.Close()

	menus := make([]TrainingMenu, 0)
	for rows.Next() {
		menu, err := scanTrainingMenu(rows)
		if err != nil {
			return nil, fmt.Errorf("scan training menu: %w", err)
		}
		menus = append(menus, menu)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate training menus: %w", err)
	}
	return menus, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (TrainingMenu, error) {
	menu, err := findTrainingMenu(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return TrainingMenu{}, ErrMenuNotFound
	}
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("find training menu by ID and owner: %w", err)
	}
	return menu, nil
}

func (r *SQLRepository) Create(ctx context.Context, menu TrainingMenu, ownerID int) (TrainingMenu, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("begin create training menu: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO training_menu
			(name, target_area_id, link, max_weight, max_reps, max_sets,
			 created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		menu.Name, menu.TargetAreaID, menu.Link, menu.MaxWeight, menu.MaxReps, menu.MaxSets, ownerID, ownerID)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("insert training menu: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("get inserted training menu ID: %w", err)
	}
	created, err := findTrainingMenu(ctx, tx, int(id), ownerID)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("load inserted training menu: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return TrainingMenu{}, fmt.Errorf("commit create training menu: %w", err)
	}
	return created, nil
}

func (r *SQLRepository) Update(ctx context.Context, menu TrainingMenu, version, ownerID int) (TrainingMenu, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("begin update training menu: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE training_menu
		SET name = ?, target_area_id = ?, link = ?, max_weight = ?, max_reps = ?, max_sets = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		menu.Name, menu.TargetAreaID, menu.Link, menu.MaxWeight, menu.MaxReps, menu.MaxSets,
		ownerID, menu.ID, ownerID, version)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("update training menu: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("read updated training menu count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM training_menu WHERE id = ? AND created_by = ?",
			menu.ID,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return TrainingMenu{}, ErrMenuNotFound
		}
		if err != nil {
			return TrainingMenu{}, fmt.Errorf("check training menu version: %w", err)
		}
		return TrainingMenu{}, ErrVersionConflict
	}
	updated, err := findTrainingMenu(ctx, tx, menu.ID, ownerID)
	if err != nil {
		return TrainingMenu{}, fmt.Errorf("load updated training menu: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return TrainingMenu{}, fmt.Errorf("commit update training menu: %w", err)
	}
	return updated, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM training_menu WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete training menu: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted training menu count: %w", err)
	}
	if affected == 0 {
		return ErrMenuNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findTrainingMenu(ctx context.Context, queryer queryRower, id, ownerID int) (TrainingMenu, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, target_area_id, link, max_weight, max_reps, max_sets,
		       created_at, updated_at, created_by, updated_by, version
		FROM training_menu
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanTrainingMenu(row)
}

func scanTrainingMenu(row rowScanner) (TrainingMenu, error) {
	var menu TrainingMenu
	var targetAreaID, maxWeight, maxReps, maxSets sql.NullInt64
	var link sql.NullString
	err := row.Scan(
		&menu.ID,
		&menu.Name,
		&targetAreaID,
		&link,
		&maxWeight,
		&maxReps,
		&maxSets,
		&menu.CreatedAt,
		&menu.UpdatedAt,
		&menu.CreatedBy,
		&menu.UpdatedBy,
		&menu.Version,
	)
	if err != nil {
		return TrainingMenu{}, err
	}
	menu.TargetAreaID = nullableInt(targetAreaID)
	menu.Link = nullableString(link)
	menu.MaxWeight = nullableInt(maxWeight)
	menu.MaxReps = nullableInt(maxReps)
	menu.MaxSets = nullableInt(maxSets)
	return menu, nil
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	converted := int(value.Int64)
	return &converted
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
