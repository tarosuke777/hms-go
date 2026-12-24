package servicelinks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrServiceLinkNotFound = errors.New("service link not found")
	ErrVersionConflict     = errors.New("service link version conflict")
)

type ServiceLink struct {
	ID                            int
	Title                         string
	Description                   *string
	URL                           string
	CreatedAt, UpdatedAt          time.Time
	CreatedBy, UpdatedBy, Version int
}

type Repository interface {
	ListByOwner(context.Context, int) ([]ServiceLink, error)
	FindByIDAndOwner(context.Context, int, int) (ServiceLink, error)
	Create(context.Context, string, *string, string, int) (ServiceLink, error)
	Update(context.Context, int, string, *string, string, int, int) (ServiceLink, error)
	DeleteByIDAndOwner(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) ListByOwner(ctx context.Context, ownerID int) ([]ServiceLink, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,title,description,url,created_at,updated_at,created_by,updated_by,version FROM service_link WHERE created_by=? ORDER BY id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list service links by owner: %w", err)
	}
	defer rows.Close()
	links := make([]ServiceLink, 0)
	for rows.Next() {
		link, err := scanServiceLink(rows)
		if err != nil {
			return nil, fmt.Errorf("scan service link: %w", err)
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate service links: %w", err)
	}
	return links, nil
}

func (r *SQLRepository) FindByIDAndOwner(ctx context.Context, id, ownerID int) (ServiceLink, error) {
	link, err := scanServiceLink(r.db.QueryRowContext(ctx, `SELECT id,title,description,url,created_at,updated_at,created_by,updated_by,version FROM service_link WHERE id=? AND created_by=?`, id, ownerID))
	if errors.Is(err, sql.ErrNoRows) {
		return ServiceLink{}, ErrServiceLinkNotFound
	}
	if err != nil {
		return ServiceLink{}, fmt.Errorf("find service link by ID and owner: %w", err)
	}
	return link, nil
}

func (r *SQLRepository) Create(ctx context.Context, title string, description *string, url string, ownerID int) (ServiceLink, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("begin create service link: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO service_link(title,description,url,created_at,updated_at,created_by,updated_by,version) VALUES(?,?,?,CURRENT_TIMESTAMP(6),CURRENT_TIMESTAMP(6),?,?,0)`, title, description, url, ownerID, ownerID)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("insert service link: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return ServiceLink{}, fmt.Errorf("get inserted service link ID: %w", err)
	}
	link, err := findServiceLink(ctx, tx, int(id), ownerID)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("load inserted service link: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ServiceLink{}, fmt.Errorf("commit create service link: %w", err)
	}
	return link, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, title string, description *string, url string, version, ownerID int) (ServiceLink, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("begin update service link: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE service_link SET title=?,description=?,url=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?`, title, description, url, ownerID, id, ownerID, version)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("update service link: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ServiceLink{}, fmt.Errorf("read updated service link count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx, `SELECT version FROM service_link WHERE id=? AND created_by=?`, id, ownerID).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ServiceLink{}, ErrServiceLinkNotFound
		}
		if err != nil {
			return ServiceLink{}, fmt.Errorf("check service link version: %w", err)
		}
		return ServiceLink{}, ErrVersionConflict
	}
	link, err := findServiceLink(ctx, tx, id, ownerID)
	if err != nil {
		return ServiceLink{}, fmt.Errorf("load updated service link: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ServiceLink{}, fmt.Errorf("commit update service link: %w", err)
	}
	return link, nil
}

func (r *SQLRepository) DeleteByIDAndOwner(ctx context.Context, id, ownerID int) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM service_link WHERE id=? AND created_by=?`, id, ownerID)
	if err != nil {
		return fmt.Errorf("delete service link: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted service link count: %w", err)
	}
	if affected == 0 {
		return ErrServiceLinkNotFound
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }
type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func findServiceLink(ctx context.Context, q queryRower, id, ownerID int) (ServiceLink, error) {
	return scanServiceLink(q.QueryRowContext(ctx, `SELECT id,title,description,url,created_at,updated_at,created_by,updated_by,version FROM service_link WHERE id=? AND created_by=?`, id, ownerID))
}
func scanServiceLink(row rowScanner) (ServiceLink, error) {
	var link ServiceLink
	err := row.Scan(&link.ID, &link.Title, &link.Description, &link.URL, &link.CreatedAt, &link.UpdatedAt, &link.CreatedBy, &link.UpdatedBy, &link.Version)
	return link, err
}
