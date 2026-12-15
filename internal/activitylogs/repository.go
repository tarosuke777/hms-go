package activitylogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrActivityLogNotFound = errors.New("activity log not found")
	ErrVersionConflict     = errors.New("activity log version conflict")
)

type ActivityLog struct {
	ID           int
	ActivityDate time.Time
	TargetType   string
	TargetID     int
	Memo         *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	CreatedBy    int
	UpdatedBy    int
	Version      int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]ActivityLog, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (ActivityLog, error)
	Create(ctx context.Context, log ActivityLog, ownerID int) (ActivityLog, error)
	Update(ctx context.Context, log ActivityLog, version, ownerID int) (ActivityLog, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type TargetChecker interface {
	TargetExists(ctx context.Context, targetType string, targetID, ownerID int) (bool, error)
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]ActivityLog, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, activity_date, target_type, target_id, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM activity_log
		WHERE created_by = ?
		ORDER BY activity_date DESC, id DESC`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list activity logs by owner: %w", err)
	}
	defer rows.Close()

	logs := make([]ActivityLog, 0)
	for rows.Next() {
		log, err := scanActivityLog(rows)
		if err != nil {
			return nil, fmt.Errorf("scan activity log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity logs: %w", err)
	}
	return logs, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (ActivityLog, error) {
	log, err := findActivityLog(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ActivityLog{}, ErrActivityLogNotFound
	}
	if err != nil {
		return ActivityLog{}, fmt.Errorf("find activity log by ID and owner: %w", err)
	}
	return normalizeLegacyType(log), nil
}

func (r *SQLRepository) Create(ctx context.Context, log ActivityLog, ownerID int) (ActivityLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("begin create activity log: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO activity_log
			(activity_date, target_type, target_id, memo,
			 created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		log.ActivityDate, log.TargetType, log.TargetID, log.Memo, ownerID, ownerID)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("insert activity log: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return ActivityLog{}, fmt.Errorf("get inserted activity log ID: %w", err)
	}
	created, err := findActivityLog(ctx, tx, int(id), ownerID)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("load inserted activity log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ActivityLog{}, fmt.Errorf("commit create activity log: %w", err)
	}
	return normalizeLegacyType(created), nil
}

func (r *SQLRepository) Update(ctx context.Context, log ActivityLog, version, ownerID int) (ActivityLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("begin update activity log: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE activity_log
		SET activity_date = ?, target_type = ?, target_id = ?, memo = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		log.ActivityDate, log.TargetType, log.TargetID, log.Memo, ownerID, log.ID, ownerID, version)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("update activity log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ActivityLog{}, fmt.Errorf("read updated activity log count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM activity_log WHERE id = ? AND created_by = ?",
			log.ID, ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ActivityLog{}, ErrActivityLogNotFound
		}
		if err != nil {
			return ActivityLog{}, fmt.Errorf("check activity log version: %w", err)
		}
		return ActivityLog{}, ErrVersionConflict
	}
	updated, err := findActivityLog(ctx, tx, log.ID, ownerID)
	if err != nil {
		return ActivityLog{}, fmt.Errorf("load updated activity log: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ActivityLog{}, fmt.Errorf("commit update activity log: %w", err)
	}
	return normalizeLegacyType(updated), nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM activity_log WHERE id = ? AND created_by = ?",
		id, ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete activity log: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted activity log count: %w", err)
	}
	if affected == 0 {
		return ErrActivityLogNotFound
	}
	return nil
}

func (r *SQLRepository) TargetExists(ctx context.Context, targetType string, targetID, ownerID int) (bool, error) {
	var exists bool
	var query string
	switch targetType {
	case TargetTypeBook:
		query = "SELECT EXISTS(SELECT 1 FROM book WHERE id = ? AND created_by = ?)"
		err := r.db.QueryRowContext(ctx, query, targetID, ownerID).Scan(&exists)
		return exists, err
	case TargetTypeVideo:
		query = "SELECT EXISTS(SELECT 1 FROM movie WHERE id = ? AND created_by = ?)"
		err := r.db.QueryRowContext(ctx, query, targetID, ownerID).Scan(&exists)
		return exists, err
	case TargetTypeGameVideo:
		query = "SELECT EXISTS(SELECT 1 FROM v_game_videos WHERE id = ?)"
		err := r.db.QueryRowContext(ctx, query, targetID).Scan(&exists)
		return exists, err
	default:
		return false, nil
	}
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findActivityLog(ctx context.Context, queryer queryRower, id, ownerID int) (ActivityLog, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, activity_date, target_type, target_id, memo,
		       created_at, updated_at, created_by, updated_by, version
		FROM activity_log
		WHERE id = ? AND created_by = ?`,
		id, ownerID,
	)
	return scanActivityLog(row)
}

func scanActivityLog(row rowScanner) (ActivityLog, error) {
	var log ActivityLog
	var memo sql.NullString
	err := row.Scan(
		&log.ID,
		&log.ActivityDate,
		&log.TargetType,
		&log.TargetID,
		&memo,
		&log.CreatedAt,
		&log.UpdatedAt,
		&log.CreatedBy,
		&log.UpdatedBy,
		&log.Version,
	)
	if err != nil {
		return ActivityLog{}, err
	}
	if memo.Valid {
		log.Memo = &memo.String
	}
	return normalizeLegacyType(log), nil
}
