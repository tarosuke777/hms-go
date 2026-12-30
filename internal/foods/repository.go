package foods

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Food struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	CaloriesKcal float64   `json:"caloriesKcal"`
	ProteinG     float64   `json:"proteinG"`
	FatG         float64   `json:"fatG"`
	CarbsG       float64   `json:"carbsG"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	CreatedBy    int       `json:"createdBy"`
	UpdatedBy    int       `json:"updatedBy"`
	Version      int       `json:"version"`
}
type Repository interface {
	List(context.Context, int) ([]Food, error)
	Get(context.Context, int, int) (Food, error)
	Save(context.Context, Food, int) (Food, error)
	Delete(context.Context, int, int) error
}
type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const columns = `id,name,calories_kcal,protein_g,fat_g,carbs_g,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (f Food, err error) {
	err = row.Scan(&f.ID, &f.Name, &f.CaloriesKcal, &f.ProteinG, &f.FatG, &f.CarbsG, &f.CreatedAt, &f.UpdatedAt, &f.CreatedBy, &f.UpdatedBy, &f.Version)
	return
}
func (r *SQLRepository) List(c context.Context, u int) ([]Food, error) {
	rows, e := r.db.QueryContext(c, "SELECT "+columns+" FROM foods WHERE created_by=? ORDER BY id", u)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Food{}
	for rows.Next() {
		f, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
func (r *SQLRepository) Get(c context.Context, id, u int) (Food, error) {
	f, e := scan(r.db.QueryRowContext(c, "SELECT "+columns+" FROM foods WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return f, e
}
func (r *SQLRepository) Save(c context.Context, f Food, u int) (Food, error) {
	if f.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO foods(name,calories_kcal,protein_g,fat_g,carbs_g,created_by,updated_by) VALUES(?,?,?,?,?,?,?)", f.Name, f.CaloriesKcal, f.ProteinG, f.FatG, f.CarbsG, u, u)
		if e != nil {
			return Food{}, fmt.Errorf("insert food: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return Food{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE foods SET name=?,calories_kcal=?,protein_g=?,fat_g=?,carbs_g=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", f.Name, f.CaloriesKcal, f.ProteinG, f.FatG, f.CarbsG, u, f.ID, u, f.Version)
	if e != nil {
		return Food{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return Food{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, f.ID, u)
		if errors.Is(e, ErrNotFound) {
			return Food{}, ErrNotFound
		}
		if e != nil {
			return Food{}, e
		}
		if cur.Version != f.Version {
			return Food{}, ErrConflict
		}
		return Food{}, ErrNotFound
	}
	return r.Get(c, f.ID, u)
}
func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM foods WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
