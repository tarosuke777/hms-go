package companies

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrCompanyNotFound = errors.New("company not found")
	ErrVersionConflict = errors.New("company version conflict")
)

type Company struct {
	ID                    int
	Name                  string
	Note                  *string
	JobApplicationHistory *string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	CreatedBy             int
	UpdatedBy             int
	Version               int
}

type Repository interface {
	ListByOwner(ctx context.Context, ownerID int) ([]Company, error)
	FindByIDAndOwner(ctx context.Context, id, ownerID int) (Company, error)
	Create(ctx context.Context, name string, note, jobApplicationHistory *string, ownerID int) (Company, error)
	Update(ctx context.Context, id int, name string, note, jobApplicationHistory *string, version, ownerID int) (Company, error)
	DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]Company, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, note, job_application_history,
		       created_at, updated_at, created_by, updated_by, version
		FROM company
		WHERE created_by = ?
		ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list companies by owner: %w", err)
	}
	defer rows.Close()

	companies := make([]Company, 0)
	for rows.Next() {
		company, err := scanCompany(rows)
		if err != nil {
			return nil, fmt.Errorf("scan company: %w", err)
		}
		companies = append(companies, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate companies: %w", err)
	}
	return companies, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (Company, error) {
	company, err := findCompany(ctx, r.db, id, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Company{}, ErrCompanyNotFound
	}
	if err != nil {
		return Company{}, fmt.Errorf("find company by ID and owner: %w", err)
	}
	return company, nil
}

func (r *SQLRepository) Create(ctx context.Context, name string, note, jobApplicationHistory *string, ownerID int) (Company, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Company{}, fmt.Errorf("begin create company: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO company
			(name, note, job_application_history, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, note, jobApplicationHistory, ownerID, ownerID)
	if err != nil {
		return Company{}, fmt.Errorf("insert company: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Company{}, fmt.Errorf("get inserted company ID: %w", err)
	}
	company, err := findCompany(ctx, tx, int(id), ownerID)
	if err != nil {
		return Company{}, fmt.Errorf("load inserted company: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Company{}, fmt.Errorf("commit create company: %w", err)
	}
	return company, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, note, jobApplicationHistory *string, version, ownerID int) (Company, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Company{}, fmt.Errorf("begin update company: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE company
		SET name = ?, note = ?, job_application_history = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND created_by = ? AND version = ?`,
		name, note, jobApplicationHistory, ownerID, id, ownerID, version)
	if err != nil {
		return Company{}, fmt.Errorf("update company: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Company{}, fmt.Errorf("read updated company count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version FROM company WHERE id = ? AND created_by = ?",
			id,
			ownerID,
		).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return Company{}, ErrCompanyNotFound
		}
		if err != nil {
			return Company{}, fmt.Errorf("check company version: %w", err)
		}
		return Company{}, ErrVersionConflict
	}
	company, err := findCompany(ctx, tx, id, ownerID)
	if err != nil {
		return Company{}, fmt.Errorf("load updated company: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Company{}, fmt.Errorf("commit update company: %w", err)
	}
	return company, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM company WHERE id = ? AND created_by = ?",
		id,
		ownerID,
	)
	if err != nil {
		return fmt.Errorf("delete company: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted company count: %w", err)
	}
	if affected == 0 {
		return ErrCompanyNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func findCompany(ctx context.Context, queryer queryRower, id, ownerID int) (Company, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, note, job_application_history,
		       created_at, updated_at, created_by, updated_by, version
		FROM company
		WHERE id = ? AND created_by = ?`,
		id,
		ownerID,
	)
	return scanCompany(row)
}

func scanCompany(row rowScanner) (Company, error) {
	var company Company
	err := row.Scan(
		&company.ID,
		&company.Name,
		&company.Note,
		&company.JobApplicationHistory,
		&company.CreatedAt,
		&company.UpdatedAt,
		&company.CreatedBy,
		&company.UpdatedBy,
		&company.Version,
	)
	return company, err
}
