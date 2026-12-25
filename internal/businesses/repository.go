package businesses

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid         = errors.New("invalid business data")
	ErrNotFound        = errors.New("business not found")
	ErrCanvasNotFound  = errors.New("business model canvas not found")
	ErrVersionConflict = errors.New("version conflict")
)

type Business struct {
	ID                            int
	Name, Genre, Status, Overview string
	CreatedAt, UpdatedAt          time.Time
	CreatedBy, UpdatedBy, Version int
}

type Genre string

const (
	GenreSystemDev    Genre = "SYSTEM_DEV"
	GenreMobileApp    Genre = "MOBILE_APP"
	GenreTechMedia    Genre = "TECH_MEDIA"
	GenreDevTool      Genre = "DEV_TOOL"
	GenreSaaSService  Genre = "SAAS_SERVICE"
	GenreITConsulting Genre = "IT_CONSULTING"
	GenreOther        Genre = "OTHER"
)

type Status string

const (
	StatusIdea       Status = "IDEA"
	StatusValidation Status = "VALIDATION"
	StatusOperating  Status = "OPERATING"
	StatusWithdrawn  Status = "WITHDRAWN"
)

func isValidGenre(genre string) bool {
	switch Genre(genre) {
	case GenreSystemDev, GenreMobileApp, GenreTechMedia, GenreDevTool, GenreSaaSService, GenreITConsulting, GenreOther:
		return true
	default:
		return false
	}
}

func isValidStatus(status string) bool {
	switch Status(status) {
	case StatusIdea, StatusValidation, StatusOperating, StatusWithdrawn:
		return true
	default:
		return false
	}
}

type Canvas struct {
	ID, BusinessID                                                          int
	CustomerSegments, ValueProposition, Channels, CustomerRelationships     *string
	RevenueStreams, KeyResources, KeyActivities, KeyPartners, CostStructure *string
	CreatedAt, UpdatedAt                                                    time.Time
	CreatedBy, UpdatedBy, Version                                           int
}

type Repository interface {
	List(context.Context, int) ([]Business, error)
	Get(context.Context, int, int) (Business, error)
	Create(context.Context, Business, int) (Business, error)
	Update(context.Context, Business, int, int) (Business, error)
	Delete(context.Context, int, int) error
	GetCanvas(context.Context, int, int) (Canvas, error)
	SaveCanvas(context.Context, Canvas, int, int) (Canvas, error)
	DeleteCanvas(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

const businessFields = `id,name,genre,status,overview,created_at,updated_at,created_by,updated_by,version`

func (r *SQLRepository) List(ctx context.Context, owner int) ([]Business, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+businessFields+` FROM business WHERE created_by=? ORDER BY id`, owner)
	if err != nil {
		return nil, fmt.Errorf("list businesses: %w", err)
	}
	defer rows.Close()
	out := make([]Business, 0)
	for rows.Next() {
		b, e := scanBusiness(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (r *SQLRepository) Get(ctx context.Context, id, owner int) (Business, error) {
	b, e := scanBusiness(r.db.QueryRowContext(ctx, `SELECT `+businessFields+` FROM business WHERE id=? AND created_by=?`, id, owner))
	if errors.Is(e, sql.ErrNoRows) {
		return Business{}, ErrNotFound
	}
	return b, e
}
func (r *SQLRepository) Create(ctx context.Context, b Business, owner int) (Business, error) {
	res, e := r.db.ExecContext(ctx, `INSERT INTO business(name,genre,status,overview,created_at,updated_at,created_by,updated_by,version) VALUES(?,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,?,?,0)`, b.Name, b.Genre, b.Status, b.Overview, owner, owner)
	if e != nil {
		return Business{}, fmt.Errorf("insert business: %w", e)
	}
	id, e := res.LastInsertId()
	if e != nil {
		return Business{}, e
	}
	return r.Get(ctx, int(id), owner)
}
func (r *SQLRepository) Update(ctx context.Context, b Business, v, owner int) (Business, error) {
	res, e := r.db.ExecContext(ctx, `UPDATE business SET name=?,genre=?,status=?,overview=?,updated_at=CURRENT_TIMESTAMP,updated_by=?,version=version+1 WHERE id=? AND created_by=? AND version=?`, b.Name, b.Genre, b.Status, b.Overview, owner, b.ID, owner, v)
	if e != nil {
		return Business{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return Business{}, e
	}
	if n == 0 {
		var x int
		e = r.db.QueryRowContext(ctx, `SELECT version FROM business WHERE id=? AND created_by=?`, b.ID, owner).Scan(&x)
		if errors.Is(e, sql.ErrNoRows) {
			return Business{}, ErrNotFound
		}
		if e != nil {
			return Business{}, e
		}
		return Business{}, ErrVersionConflict
	}
	return r.Get(ctx, b.ID, owner)
}
func (r *SQLRepository) Delete(ctx context.Context, id, owner int) error {
	res, e := r.db.ExecContext(ctx, `DELETE FROM business WHERE id=? AND created_by=?`, id, owner)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrNotFound
	}
	return e
}

const canvasFields = `id,business_id,customer_segments,value_proposition,channels,customer_relationships,revenue_streams,key_resources,key_activities,key_partners,cost_structure,created_at,updated_at,created_by,updated_by,version`

func (r *SQLRepository) GetCanvas(ctx context.Context, id, owner int) (Canvas, error) {
	c, e := scanCanvas(r.db.QueryRowContext(ctx, `SELECT `+canvasFields+` FROM business_model_canvas WHERE business_id=? AND EXISTS(SELECT 1 FROM business WHERE id=? AND created_by=?)`, id, id, owner))
	if errors.Is(e, sql.ErrNoRows) {
		return Canvas{}, ErrCanvasNotFound
	}
	return c, e
}
func (r *SQLRepository) SaveCanvas(ctx context.Context, c Canvas, v, owner int) (Canvas, error) {
	if c.ID == 0 {
		res, e := r.db.ExecContext(ctx, `INSERT INTO business_model_canvas(business_id,customer_segments,value_proposition,channels,customer_relationships,revenue_streams,key_resources,key_activities,key_partners,cost_structure,created_at,updated_at,created_by,updated_by,version) SELECT ?,?,?,?,?,?,?,?, ?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,?,?,0 FROM business WHERE id=? AND created_by=?`, c.BusinessID, c.CustomerSegments, c.ValueProposition, c.Channels, c.CustomerRelationships, c.RevenueStreams, c.KeyResources, c.KeyActivities, c.KeyPartners, c.CostStructure, owner, owner, c.BusinessID, owner)
		if e != nil {
			return Canvas{}, e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return Canvas{}, ErrNotFound
		}
		return r.GetCanvas(ctx, c.BusinessID, owner)
	}
	res, e := r.db.ExecContext(ctx, `UPDATE business_model_canvas SET customer_segments=?,value_proposition=?,channels=?,customer_relationships=?,revenue_streams=?,key_resources=?,key_activities=?,key_partners=?,cost_structure=?,updated_at=CURRENT_TIMESTAMP,updated_by=?,version=version+1 WHERE id=? AND business_id=? AND version=? AND EXISTS(SELECT 1 FROM business WHERE id=? AND created_by=?)`, c.CustomerSegments, c.ValueProposition, c.Channels, c.CustomerRelationships, c.RevenueStreams, c.KeyResources, c.KeyActivities, c.KeyPartners, c.CostStructure, owner, c.ID, c.BusinessID, v, c.BusinessID, owner)
	if e != nil {
		return Canvas{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return Canvas{}, e
	}
	if n == 0 {
		return Canvas{}, ErrVersionConflict
	}
	return r.GetCanvas(ctx, c.BusinessID, owner)
}
func (r *SQLRepository) DeleteCanvas(ctx context.Context, id, owner int) error {
	res, e := r.db.ExecContext(ctx, `DELETE c FROM business_model_canvas c JOIN business b ON b.id=c.business_id WHERE c.business_id=? AND b.created_by=?`, id, owner)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n == 0 {
		return ErrCanvasNotFound
	}
	return e
}

type scanner interface{ Scan(...any) error }

func scanBusiness(s scanner) (Business, error) {
	var b Business
	e := s.Scan(&b.ID, &b.Name, &b.Genre, &b.Status, &b.Overview, &b.CreatedAt, &b.UpdatedAt, &b.CreatedBy, &b.UpdatedBy, &b.Version)
	return b, e
}
func scanCanvas(s scanner) (Canvas, error) {
	var c Canvas
	var a, b, d, e, f, g, h, i, j sql.NullString
	err := s.Scan(&c.ID, &c.BusinessID, &a, &b, &d, &e, &f, &g, &h, &i, &j, &c.CreatedAt, &c.UpdatedAt, &c.CreatedBy, &c.UpdatedBy, &c.Version)
	if err != nil {
		return Canvas{}, err
	}
	ptr := func(n sql.NullString) *string {
		if n.Valid {
			return &n.String
		}
		return nil
	}
	c.CustomerSegments = ptr(a)
	c.ValueProposition = ptr(b)
	c.Channels = ptr(d)
	c.CustomerRelationships = ptr(e)
	c.RevenueStreams = ptr(f)
	c.KeyResources = ptr(g)
	c.KeyActivities = ptr(h)
	c.KeyPartners = ptr(i)
	c.CostStructure = ptr(j)
	return c, nil
}
