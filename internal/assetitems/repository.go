package assetitems

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type AssetItem struct {
	ID        int       `json:"id"`
	Category  string    `json:"category" doc:"Asset item category" enum:"SAVING,INVESTMENT"`
	Name      string    `json:"name"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}

type Repository interface {
	List(context.Context, int) ([]AssetItem, error)
	Get(context.Context, int, int) (AssetItem, error)
	Save(context.Context, AssetItem, int) (AssetItem, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const columns = `id,category,name,note,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (item AssetItem, err error) {
	var note sql.NullString
	err = row.Scan(&item.ID, &item.Category, &item.Name, &note, &item.CreatedAt, &item.UpdatedAt, &item.CreatedBy, &item.UpdatedBy, &item.Version)
	if err != nil {
		return
	}
	if note.Valid {
		item.Note = &note.String
	}
	return
}

func (r *SQLRepository) List(c context.Context, u int) ([]AssetItem, error) {
	rows, e := r.db.QueryContext(c, "SELECT "+columns+" FROM asset_items WHERE created_by=? ORDER BY category,id", u)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []AssetItem{}
	for rows.Next() {
		item, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *SQLRepository) Get(c context.Context, id, u int) (AssetItem, error) {
	item, e := scan(r.db.QueryRowContext(c, "SELECT "+columns+" FROM asset_items WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return item, e
}

func (r *SQLRepository) Save(c context.Context, item AssetItem, u int) (AssetItem, error) {
	if item.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO asset_items(category,name,note,created_by,updated_by) VALUES(?,?,?,?,?)", item.Category, item.Name, item.Note, u, u)
		if e != nil {
			return AssetItem{}, fmt.Errorf("insert asset item: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return AssetItem{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE asset_items SET category=?,name=?,note=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", item.Category, item.Name, item.Note, u, item.ID, u, item.Version)
	if e != nil {
		return AssetItem{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return AssetItem{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, item.ID, u)
		if errors.Is(e, ErrNotFound) {
			return AssetItem{}, ErrNotFound
		}
		if e != nil {
			return AssetItem{}, e
		}
		if cur.Version != item.Version {
			return AssetItem{}, ErrConflict
		}
		return AssetItem{}, ErrNotFound
	}
	return r.Get(c, item.ID, u)
}

func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM asset_items WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
