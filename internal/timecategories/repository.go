package timecategories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type TimeCategory struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	GroupCode string    `json:"groupCode" doc:"Category group code" enum:"advance,condition,leisure"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}

type Repository interface {
	List(context.Context, int) ([]TimeCategory, error)
	Get(context.Context, int, int) (TimeCategory, error)
	Save(context.Context, TimeCategory, int) (TimeCategory, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const columns = `id,name,group_code,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (tc TimeCategory, err error) {
	err = row.Scan(&tc.ID, &tc.Name, &tc.GroupCode, &tc.CreatedAt, &tc.UpdatedAt, &tc.CreatedBy, &tc.UpdatedBy, &tc.Version)
	return
}

func (r *SQLRepository) List(c context.Context, u int) ([]TimeCategory, error) {
	rows, e := r.db.QueryContext(c, "SELECT "+columns+" FROM time_categories WHERE created_by=? ORDER BY id", u)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []TimeCategory{}
	for rows.Next() {
		tc, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

func (r *SQLRepository) Get(c context.Context, id, u int) (TimeCategory, error) {
	tc, e := scan(r.db.QueryRowContext(c, "SELECT "+columns+" FROM time_categories WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return tc, e
}

func (r *SQLRepository) Save(c context.Context, tc TimeCategory, u int) (TimeCategory, error) {
	if tc.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO time_categories(name,group_code,created_by,updated_by) VALUES(?,?,?,?)", tc.Name, tc.GroupCode, u, u)
		if e != nil {
			return TimeCategory{}, fmt.Errorf("insert time category: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return TimeCategory{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE time_categories SET name=?,group_code=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", tc.Name, tc.GroupCode, u, tc.ID, u, tc.Version)
	if e != nil {
		return TimeCategory{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return TimeCategory{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, tc.ID, u)
		if errors.Is(e, ErrNotFound) {
			return TimeCategory{}, ErrNotFound
		}
		if e != nil {
			return TimeCategory{}, e
		}
		if cur.Version != tc.Version {
			return TimeCategory{}, ErrConflict
		}
		return TimeCategory{}, ErrNotFound
	}
	return r.Get(c, tc.ID, u)
}

func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM time_categories WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
