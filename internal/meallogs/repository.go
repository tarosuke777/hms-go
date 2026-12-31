package meallogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type MealLog struct {
	ID        int       `json:"id"`
	EatenDate string    `json:"eatenDate"`
	MealType  *string   `json:"mealType" doc:"Meal type" enum:"breakfast,lunch,dinner,snack"`
	FoodID    int       `json:"foodId"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}
type DailyNutritionSummary struct {
	EatenDate    string  `json:"eatenDate"`
	CaloriesKcal float64 `json:"caloriesKcal"`
	ProteinG     float64 `json:"proteinG"`
	FatG         float64 `json:"fatG"`
	CarbsG       float64 `json:"carbsG"`
}
type Repository interface {
	List(context.Context, int, *string) ([]MealLog, error)
	DailySummary(context.Context, int, *string, *string) ([]DailyNutritionSummary, error)
	Get(context.Context, int, int) (MealLog, error)
	Save(context.Context, MealLog, int) (MealLog, error)
	Delete(context.Context, int, int) error
}
type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const cols = `id,eaten_date,meal_type,food_id,note,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (m MealLog, err error) {
	var d time.Time
	var typ, note sql.NullString
	err = row.Scan(&m.ID, &d, &typ, &m.FoodID, &note, &m.CreatedAt, &m.UpdatedAt, &m.CreatedBy, &m.UpdatedBy, &m.Version)
	if err != nil {
		return
	}
	m.EatenDate = d.Format("2006-01-02")
	if typ.Valid {
		m.MealType = &typ.String
	}
	if note.Valid {
		m.Note = &note.String
	}
	return
}
func (r *SQLRepository) List(c context.Context, u int, d *string) ([]MealLog, error) {
	q := "SELECT " + cols + " FROM meal_logs WHERE created_by=?"
	a := []any{u}
	if d != nil {
		q += " AND eaten_date=?"
		a = append(a, *d)
	}
	q += " ORDER BY eaten_date DESC,id DESC"
	rows, e := r.db.QueryContext(c, q, a...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MealLog{}
	for rows.Next() {
		m, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (r *SQLRepository) DailySummary(c context.Context, u int, startDate, endDate *string) ([]DailyNutritionSummary, error) {
	q := `SELECT m.eaten_date,
		COALESCE(SUM(f.calories_kcal), 0),
		COALESCE(SUM(f.protein_g), 0),
		COALESCE(SUM(f.fat_g), 0),
		COALESCE(SUM(f.carbs_g), 0)
		FROM meal_logs m
		INNER JOIN foods f ON f.id = m.food_id
		WHERE m.created_by=?`
	a := []any{u}
	if startDate != nil {
		q += " AND m.eaten_date>=?"
		a = append(a, *startDate)
	}
	if endDate != nil {
		q += " AND m.eaten_date<=?"
		a = append(a, *endDate)
	}
	q += " GROUP BY m.eaten_date ORDER BY m.eaten_date DESC"
	rows, e := r.db.QueryContext(c, q, a...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []DailyNutritionSummary{}
	for rows.Next() {
		var d time.Time
		var item DailyNutritionSummary
		if e := rows.Scan(&d, &item.CaloriesKcal, &item.ProteinG, &item.FatG, &item.CarbsG); e != nil {
			return nil, e
		}
		item.EatenDate = d.Format("2006-01-02")
		out = append(out, item)
	}
	return out, rows.Err()
}
func (r *SQLRepository) Get(c context.Context, id, u int) (MealLog, error) {
	m, e := scan(r.db.QueryRowContext(c, "SELECT "+cols+" FROM meal_logs WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return m, e
}
func (r *SQLRepository) Save(c context.Context, m MealLog, u int) (MealLog, error) {
	if m.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO meal_logs(eaten_date,meal_type,food_id,note,created_by,updated_by) VALUES(?,?,?,?,?,?)", m.EatenDate, m.MealType, m.FoodID, m.Note, u, u)
		if e != nil {
			return MealLog{}, fmt.Errorf("insert meal log: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return MealLog{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE meal_logs SET eaten_date=?,meal_type=?,food_id=?,note=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", m.EatenDate, m.MealType, m.FoodID, m.Note, u, m.ID, u, m.Version)
	if e != nil {
		return MealLog{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return MealLog{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, m.ID, u)
		if errors.Is(e, ErrNotFound) {
			return MealLog{}, ErrNotFound
		}
		if e != nil {
			return MealLog{}, e
		}
		if cur.Version != m.Version {
			return MealLog{}, ErrConflict
		}
		return MealLog{}, ErrNotFound
	}
	return r.Get(c, m.ID, u)
}
func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM meal_logs WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
