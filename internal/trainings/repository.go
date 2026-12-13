package trainings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrTrainingNotFound = errors.New("training not found")
	ErrVersionConflict  = errors.New("training version conflict")
)

type Training struct {
	ID             int
	TrainingDate   time.Time
	TrainingMenuID *int
	TrainingAreaID *int
	Weight         *int
	Reps           *int
	Sets           *int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CreatedBy      int
	UpdatedBy      int
	Version        int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]Training, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Training, error)
	Create(ctx context.Context, training Training, ownerID int) (Training, error)
	Update(ctx context.Context, training Training, version, ownerID int) (Training, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Training, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.training_id, t.training_date, t.training_menu_id, tm.target_area_id,
		       t.weight, t.reps, t.sets, t.created_at, t.updated_at,
		       t.created_by, t.updated_by, t.version
		FROM training t
		LEFT JOIN training_menu tm ON tm.id = t.training_menu_id
		WHERE t.created_by = ?
		ORDER BY t.training_date DESC, t.training_id DESC`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list trainings by owner: %w", err)
	}
	defer rows.Close()

	trainings := make([]Training, 0)
	for rows.Next() {
		training, err := scanTraining(rows)
		if err != nil {
			return nil, fmt.Errorf("scan training: %w", err)
		}
		trainings = append(trainings, training)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trainings: %w", err)
	}
	return trainings, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Training, error) {
	training, err := findTraining(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Training{}, ErrTrainingNotFound
	}
	if err != nil {
		return Training{}, fmt.Errorf("find training by ID and owner: %w", err)
	}
	return training, nil
}

func (r *SQLRepository) Create(ctx context.Context, training Training, ownerID int) (Training, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Training{}, fmt.Errorf("begin create training: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO training
			(training_date, training_menu_id, weight, reps, sets,
			 created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		training.TrainingDate, training.TrainingMenuID, training.Weight, training.Reps,
		training.Sets, ownerID, ownerID)
	if err != nil {
		return Training{}, fmt.Errorf("insert training: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Training{}, fmt.Errorf("get inserted training ID: %w", err)
	}
	created, err := findTraining(ctx, tx, int(id), ownerID)
	if err != nil {
		return Training{}, fmt.Errorf("load inserted training: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Training{}, fmt.Errorf("commit create training: %w", err)
	}
	return created, nil
}

func (r *SQLRepository) Update(ctx context.Context, training Training, version, ownerID int) (Training, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Training{}, fmt.Errorf("begin update training: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE training
		SET training_date = ?, training_menu_id = ?, weight = ?, reps = ?, sets = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE training_id = ? AND created_by = ? AND version = ?`,
		training.TrainingDate, training.TrainingMenuID, training.Weight, training.Reps,
		training.Sets, ownerID, training.ID, ownerID, version)
	if err != nil {
		return Training{}, fmt.Errorf("update training: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Training{}, fmt.Errorf("read updated training count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM training WHERE training_id = ? AND created_by = ?",
			training.ID,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Training{}, ErrTrainingNotFound
		}
		if err != nil {
			return Training{}, fmt.Errorf("check training version: %w", err)
		}
		return Training{}, ErrVersionConflict
	}
	updated, err := findTraining(ctx, tx, training.ID, ownerID)
	if err != nil {
		return Training{}, fmt.Errorf("load updated training: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Training{}, fmt.Errorf("commit update training: %w", err)
	}
	return updated, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM training WHERE training_id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete training: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted training count: %w", err)
	}
	if affected == 0 {
		return ErrTrainingNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findTraining(ctx context.Context, queryer queryRower, id, ownerID int) (Training, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT t.training_id, t.training_date, t.training_menu_id, tm.target_area_id,
		       t.weight, t.reps, t.sets, t.created_at, t.updated_at,
		       t.created_by, t.updated_by, t.version
		FROM training t
		LEFT JOIN training_menu tm ON tm.id = t.training_menu_id
		WHERE t.training_id = ? AND t.created_by = ?`,
		id,
		ownerID,
	)
	return scanTraining(row)
}

func scanTraining(row rowScanner) (Training, error) {
	var training Training
	var trainingMenuID, trainingAreaID, weight, reps, sets sql.NullInt64
	err := row.Scan(
		&training.ID,
		&training.TrainingDate,
		&trainingMenuID,
		&trainingAreaID,
		&weight,
		&reps,
		&sets,
		&training.CreatedAt,
		&training.UpdatedAt,
		&training.CreatedBy,
		&training.UpdatedBy,
		&training.Version,
	)
	if err != nil {
		return Training{}, err
	}
	training.TrainingMenuID = nullableInt(trainingMenuID)
	training.TrainingAreaID = nullableInt(trainingAreaID)
	training.Weight = nullableInt(weight)
	training.Reps = nullableInt(reps)
	training.Sets = nullableInt(sets)
	return training, nil
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	converted := int(value.Int64)
	return &converted
}
