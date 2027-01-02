package memorynotes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type MemoryNote struct {
	ID        int       `json:"id"`
	Kind      string    `json:"kind" doc:"Memory note kind" enum:"RECALL,IMAGINE"`
	Title     string    `json:"title"`
	Cue       *string   `json:"cue"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}

type Repository interface {
	List(context.Context, int, string) ([]MemoryNote, error)
	Get(context.Context, int, int) (MemoryNote, error)
	Save(context.Context, MemoryNote, int) (MemoryNote, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db} }

const columns = `id,kind,title,cue,body,created_at,updated_at,created_by,updated_by,version`

func scan(row interface{ Scan(...any) error }) (note MemoryNote, err error) {
	var cue sql.NullString
	err = row.Scan(&note.ID, &note.Kind, &note.Title, &cue, &note.Body, &note.CreatedAt, &note.UpdatedAt, &note.CreatedBy, &note.UpdatedBy, &note.Version)
	if err != nil {
		return
	}
	if cue.Valid {
		note.Cue = &cue.String
	}
	return
}

func (r *SQLRepository) List(c context.Context, u int, kind string) ([]MemoryNote, error) {
	query := "SELECT " + columns + " FROM memory_notes WHERE created_by=?"
	args := []any{u}
	if kind != "" {
		query += " AND kind=?"
		args = append(args, kind)
	}
	query += " ORDER BY created_at DESC, id DESC"
	rows, e := r.db.QueryContext(c, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MemoryNote{}
	for rows.Next() {
		note, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, note)
	}
	return out, rows.Err()
}

func (r *SQLRepository) Get(c context.Context, id, u int) (MemoryNote, error) {
	note, e := scan(r.db.QueryRowContext(c, "SELECT "+columns+" FROM memory_notes WHERE id=? AND created_by=?", id, u))
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return note, e
}

func (r *SQLRepository) Save(c context.Context, note MemoryNote, u int) (MemoryNote, error) {
	if note.ID == 0 {
		res, e := r.db.ExecContext(c, "INSERT INTO memory_notes(kind,title,cue,body,created_by,updated_by) VALUES(?,?,?,?,?,?)", note.Kind, note.Title, note.Cue, note.Body, u, u)
		if e != nil {
			return MemoryNote{}, fmt.Errorf("insert memory note: %w", e)
		}
		id, e := res.LastInsertId()
		if e != nil {
			return MemoryNote{}, e
		}
		return r.Get(c, int(id), u)
	}
	res, e := r.db.ExecContext(c, "UPDATE memory_notes SET kind=?,title=?,cue=?,body=?,updated_at=CURRENT_TIMESTAMP(6),updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?", note.Kind, note.Title, note.Cue, note.Body, u, note.ID, u, note.Version)
	if e != nil {
		return MemoryNote{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return MemoryNote{}, e
	}
	if n == 0 {
		cur, e := r.Get(c, note.ID, u)
		if errors.Is(e, ErrNotFound) {
			return MemoryNote{}, ErrNotFound
		}
		if e != nil {
			return MemoryNote{}, e
		}
		if cur.Version != note.Version {
			return MemoryNote{}, ErrConflict
		}
		return MemoryNote{}, ErrNotFound
	}
	return r.Get(c, note.ID, u)
}

func (r *SQLRepository) Delete(c context.Context, id, u int) error {
	res, e := r.db.ExecContext(c, "DELETE FROM memory_notes WHERE id=? AND created_by=?", id, u)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}
