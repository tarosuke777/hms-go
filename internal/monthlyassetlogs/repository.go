package monthlyassetlogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type MonthlyAssetLog struct {
	ID               int       `json:"id"`
	AssetItemID      int       `json:"assetItemId"`
	TargetMonth      string    `json:"targetMonth"`
	EvaluationAmount int64     `json:"evaluationAmount"`
	Memo             *string   `json:"memo"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	CreatedBy        int       `json:"createdBy"`
	UpdatedBy        int       `json:"updatedBy"`
	Version          int       `json:"version"`
}

type Repository interface {
	List(context.Context, int, *string) ([]MonthlyAssetLog, error)
	Get(context.Context, int, int) (MonthlyAssetLog, error)
	Save(context.Context, MonthlyAssetLog, int) (MonthlyAssetLog, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const cols = `id,asset_item_id,target_month,evaluation_amount,memo,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (l MonthlyAssetLog, err error) {
	var memo sql.NullString
	err = row.Scan(&l.ID, &l.AssetItemID, &l.TargetMonth, &l.EvaluationAmount, &memo, &l.CreatedAt, &l.UpdatedAt, &l.CreatedBy, &l.UpdatedBy, &l.Version)
	if err != nil {
		return
	}
	if memo.Valid {
		l.Memo = &memo.String
	}
	return
}

func (r *SQLRepository) List(c context.Context, u int, targetMonth *string) ([]MonthlyAssetLog, error) {
	q := "SELECT " + cols + " FROM monthly_asset_logs WHERE created_by=?"
	a := []any{u}
	if targetMonth != nil {
		q += " AND target_month=?"
		a = append(a, *targetMonth)
	}
	q += " ORDER BY target_month DESC,id DESC"
	rows, e := r.db.QueryContext(c, q, a...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MonthlyAssetLog{}
	for rows.Next() {
		l, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *SQLRepository) Get(c context.Context, id, u int) (MonthlyAssetLog, error) {
	l, e := scan(r.db.QueryRowContext(c, "SELECT "+cols+" FROM monthly_asset_logs WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return l, e
}

func (r *SQLRepository) Save(c context.Context, l MonthlyAssetLog, u int) (MonthlyAssetLog, error) {
	if l.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO monthly_asset_logs(asset_item_id,target_month,evaluation_amount,memo,created_by,updated_by) VALUES(?,?,?,?,?,?)", l.AssetItemID, l.TargetMonth, l.EvaluationAmount, l.Memo, u, u)
		if e != nil {
			return MonthlyAssetLog{}, fmt.Errorf("insert monthly asset log: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return MonthlyAssetLog{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE monthly_asset_logs SET asset_item_id=?,target_month=?,evaluation_amount=?,memo=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", l.AssetItemID, l.TargetMonth, l.EvaluationAmount, l.Memo, u, l.ID, u, l.Version)
	if e != nil {
		return MonthlyAssetLog{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return MonthlyAssetLog{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, l.ID, u)
		if errors.Is(e, ErrNotFound) {
			return MonthlyAssetLog{}, ErrNotFound
		}
		if e != nil {
			return MonthlyAssetLog{}, e
		}
		if cur.Version != l.Version {
			return MonthlyAssetLog{}, ErrConflict
		}
		return MonthlyAssetLog{}, ErrNotFound
	}
	return r.Get(c, l.ID, u)
}

func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM monthly_asset_logs WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
