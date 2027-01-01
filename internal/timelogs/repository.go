package timelogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type TimeLog struct {
	ID         int       `json:"id"`
	CategoryID int       `json:"categoryId"`
	LogDate    string    `json:"logDate"`
	Minutes    int       `json:"minutes"`
	Seconds    int       `json:"seconds"`
	Memo       *string   `json:"memo"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	CreatedBy  int       `json:"createdBy"`
	UpdatedBy  int       `json:"updatedBy"`
	Version    int       `json:"version"`
}

type DailyTimeSummary struct {
	LogDate          string `json:"logDate"`
	TotalSeconds     int    `json:"totalSeconds"`
	AdvanceSeconds   int    `json:"advanceSeconds"`
	ConditionSeconds int    `json:"conditionSeconds"`
	LeisureSeconds   int    `json:"leisureSeconds"`
}

type Repository interface {
	List(context.Context, int, *string) ([]TimeLog, error)
	DailySummary(context.Context, int, *string, *string) ([]DailyTimeSummary, error)
	Get(context.Context, int, int) (TimeLog, error)
	Save(context.Context, TimeLog, int) (TimeLog, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const cols = `id,category_id,log_date,minutes,seconds,memo,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (tl TimeLog, err error) {
	var d time.Time
	var memo sql.NullString
	err = row.Scan(&tl.ID, &tl.CategoryID, &d, &tl.Minutes, &tl.Seconds, &memo, &tl.CreatedAt, &tl.UpdatedAt, &tl.CreatedBy, &tl.UpdatedBy, &tl.Version)
	if err != nil {
		return
	}
	tl.LogDate = d.Format("2006-01-02")
	if memo.Valid {
		tl.Memo = &memo.String
	}
	return
}

func (r *SQLRepository) List(c context.Context, u int, d *string) ([]TimeLog, error) {
	q := "SELECT " + cols + " FROM time_logs WHERE created_by=?"
	a := []any{u}
	if d != nil {
		q += " AND log_date=?"
		a = append(a, *d)
	}
	q += " ORDER BY log_date DESC,id DESC"
	rows, e := r.db.QueryContext(c, q, a...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []TimeLog{}
	for rows.Next() {
		tl, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, tl)
	}
	return out, rows.Err()
}

func (r *SQLRepository) DailySummary(c context.Context, u int, startDate, endDate *string) ([]DailyTimeSummary, error) {
	q := `SELECT tl.log_date,
		COALESCE(SUM(tl.minutes * 60 + tl.seconds), 0),
		COALESCE(SUM(CASE WHEN tc.group_code = 'advance' THEN tl.minutes * 60 + tl.seconds ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN tc.group_code = 'condition' THEN tl.minutes * 60 + tl.seconds ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN tc.group_code = 'leisure' THEN tl.minutes * 60 + tl.seconds ELSE 0 END), 0)
		FROM time_logs tl
		INNER JOIN time_categories tc ON tc.id = tl.category_id
		WHERE tl.created_by=?`
	a := []any{u}
	if startDate != nil {
		q += " AND tl.log_date>=?"
		a = append(a, *startDate)
	}
	if endDate != nil {
		q += " AND tl.log_date<=?"
		a = append(a, *endDate)
	}
	q += " GROUP BY tl.log_date ORDER BY tl.log_date DESC"
	rows, e := r.db.QueryContext(c, q, a...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []DailyTimeSummary{}
	for rows.Next() {
		var d time.Time
		var item DailyTimeSummary
		if e := rows.Scan(&d, &item.TotalSeconds, &item.AdvanceSeconds, &item.ConditionSeconds, &item.LeisureSeconds); e != nil {
			return nil, e
		}
		item.LogDate = d.Format("2006-01-02")
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *SQLRepository) Get(c context.Context, id, u int) (TimeLog, error) {
	tl, e := scan(r.db.QueryRowContext(c, "SELECT "+cols+" FROM time_logs WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return tl, e
}

func (r *SQLRepository) Save(c context.Context, tl TimeLog, u int) (TimeLog, error) {
	if tl.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO time_logs(category_id,log_date,minutes,seconds,memo,created_by,updated_by) VALUES(?,?,?,?,?,?,?)", tl.CategoryID, tl.LogDate, tl.Minutes, tl.Seconds, tl.Memo, u, u)
		if e != nil {
			return TimeLog{}, fmt.Errorf("insert time log: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return TimeLog{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE time_logs SET category_id=?,log_date=?,minutes=?,seconds=?,memo=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", tl.CategoryID, tl.LogDate, tl.Minutes, tl.Seconds, tl.Memo, u, tl.ID, u, tl.Version)
	if e != nil {
		return TimeLog{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return TimeLog{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, tl.ID, u)
		if errors.Is(e, ErrNotFound) {
			return TimeLog{}, ErrNotFound
		}
		if e != nil {
			return TimeLog{}, e
		}
		if cur.Version != tl.Version {
			return TimeLog{}, ErrConflict
		}
		return TimeLog{}, ErrNotFound
	}
	return r.Get(c, tl.ID, u)
}

func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM time_logs WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
