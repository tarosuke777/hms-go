package codinglogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

var (
	ErrInvalid         = errors.New("invalid coding log")
	ErrNotFound        = errors.New("coding log not found")
	ErrVersionConflict = errors.New("coding log version conflict")
)

type CodingLog struct {
	ID         int
	ProblemURL string
	SolvedDate time.Time
	Memo       *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CreatedBy  int
	UpdatedBy  int
	Version    int
}

type Repository interface {
	List(context.Context, int) ([]CodingLog, error)
	Get(context.Context, int, int) (CodingLog, error)
	Create(context.Context, CodingLog, int) (CodingLog, error)
	Update(context.Context, CodingLog, int, int) (CodingLog, error)
	Delete(context.Context, int, int) error
}

type SQLRepository struct{ db *sql.DB }

func NewSQLRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) List(ctx context.Context, owner int) ([]CodingLog, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version FROM coding_log WHERE created_by = ? ORDER BY solved_date DESC, id DESC`, owner)
	if err != nil {
		return nil, fmt.Errorf("list coding logs: %w", err)
	}
	defer rows.Close()
	logs := make([]CodingLog, 0)
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}
func (r *SQLRepository) Get(ctx context.Context, id, owner int) (CodingLog, error) {
	v, err := scan(r.db.QueryRowContext(ctx, `SELECT id, problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version FROM coding_log WHERE id = ? AND created_by = ?`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return CodingLog{}, ErrNotFound
	}
	if err != nil {
		return CodingLog{}, fmt.Errorf("get coding log: %w", err)
	}
	return v, nil
}
func (r *SQLRepository) Create(ctx context.Context, v CodingLog, owner int) (CodingLog, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO coding_log (problem_url, solved_date, memo, created_at, updated_at, created_by, updated_by, version) VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`, v.ProblemURL, v.SolvedDate, v.Memo, owner, owner)
	if err != nil {
		return CodingLog{}, fmt.Errorf("insert coding log: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return CodingLog{}, err
	}
	return r.Get(ctx, int(id), owner)
}
func (r *SQLRepository) Update(ctx context.Context, v CodingLog, version, owner int) (CodingLog, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE coding_log SET problem_url = ?, solved_date = ?, memo = ?, updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1 WHERE id = ? AND created_by = ? AND version = ?`, v.ProblemURL, v.SolvedDate, v.Memo, owner, v.ID, owner, version)
	if err != nil {
		return CodingLog{}, fmt.Errorf("update coding log: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return CodingLog{}, err
	}
	if n == 0 {
		_, err := r.Get(ctx, v.ID, owner)
		if errors.Is(err, ErrNotFound) {
			return CodingLog{}, ErrNotFound
		}
		if err != nil {
			return CodingLog{}, err
		}
		return CodingLog{}, ErrVersionConflict
	}
	return r.Get(ctx, v.ID, owner)
}
func (r *SQLRepository) Delete(ctx context.Context, id, owner int) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM coding_log WHERE id = ? AND created_by = ?`, id, owner)
	if err != nil {
		return fmt.Errorf("delete coding log: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (CodingLog, error) {
	var v CodingLog
	var memo sql.NullString
	err := row.Scan(&v.ID, &v.ProblemURL, &v.SolvedDate, &memo, &v.CreatedAt, &v.UpdatedAt, &v.CreatedBy, &v.UpdatedBy, &v.Version)
	if memo.Valid {
		v.Memo = &memo.String
	}
	return v, err
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }
func (s *Service) List(ctx context.Context, owner int) ([]CodingLog, error) {
	if owner <= 0 {
		return nil, ErrInvalid
	}
	return s.repo.List(ctx, owner)
}
func (s *Service) Get(ctx context.Context, id, owner int) (CodingLog, error) {
	if id <= 0 || owner <= 0 {
		return CodingLog{}, ErrInvalid
	}
	return s.repo.Get(ctx, id, owner)
}
func (s *Service) Create(ctx context.Context, v CodingLog, owner int) (CodingLog, error) {
	if err := validate(v, owner); err != nil {
		return CodingLog{}, err
	}
	return s.repo.Create(ctx, v, owner)
}
func (s *Service) Update(ctx context.Context, v CodingLog, version, owner int) (CodingLog, error) {
	if v.ID <= 0 || version < 0 {
		return CodingLog{}, ErrInvalid
	}
	if err := validate(v, owner); err != nil {
		return CodingLog{}, err
	}
	return s.repo.Update(ctx, v, version, owner)
}
func (s *Service) Delete(ctx context.Context, id, owner int) error {
	if id <= 0 || owner <= 0 {
		return ErrInvalid
	}
	return s.repo.Delete(ctx, id, owner)
}
func validate(v CodingLog, owner int) error {
	if owner <= 0 || v.SolvedDate.IsZero() || len(v.ProblemURL) == 0 || utf8.RuneCountInString(v.ProblemURL) > 512 || v.Memo != nil && utf8.RuneCountInString(*v.Memo) > 65535 {
		return ErrInvalid
	}
	return nil
}
func ParseDate(s string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, ErrInvalid
	}
	return d, nil
}

type Handler struct{ service *Service }

func NewHandler(s *Service) *Handler { return &Handler{service: s} }

type listInput struct{}
type idInput struct {
	ID int `path:"id"`
}
type createInput struct {
	Body struct {
		ProblemURL string  `json:"problemUrl"`
		SolvedDate string  `json:"solvedDate"`
		Memo       *string `json:"memo,omitempty"`
	}
}
type updateInput struct {
	ID   int `path:"id"`
	Body struct {
		ProblemURL string  `json:"problemUrl"`
		SolvedDate string  `json:"solvedDate"`
		Memo       *string `json:"memo,omitempty"`
		Version    int     `json:"version"`
	}
}
type response struct{ Body CodingLogResponse }
type listResponse struct{ Body []CodingLogResponse }
type CodingLogResponse struct {
	ID         int       `json:"id"`
	ProblemURL string    `json:"problemUrl"`
	SolvedDate string    `json:"solvedDate"`
	Memo       *string   `json:"memo"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	CreatedBy  int       `json:"createdBy"`
	UpdatedBy  int       `json:"updatedBy"`
	Version    int       `json:"version"`
}

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listCodingLogs", Method: http.MethodGet, Path: "/api/coding-logs", Summary: "List the authenticated user's coding logs", Tags: []string{"Coding Logs"}, Errors: []int{401, 500, 503}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getCodingLog", Method: http.MethodGet, Path: "/api/coding-logs/{id}", Summary: "Get a coding log", Tags: []string{"Coding Logs"}, Errors: []int{400, 401, 404, 500, 503}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createCodingLog", Method: http.MethodPost, Path: "/api/coding-logs", Summary: "Create a coding log", Tags: []string{"Coding Logs"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 500, 503}, Security: sec}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateCodingLog", Method: http.MethodPut, Path: "/api/coding-logs/{id}", Summary: "Update a coding log", Tags: []string{"Coding Logs"}, Errors: []int{400, 401, 404, 409, 500, 503}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteCodingLog", Method: http.MethodDelete, Path: "/api/coding-logs/{id}", Summary: "Delete a coding log", Tags: []string{"Coding Logs"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: sec}, h.delete)
}
func (h *Handler) list(ctx context.Context, _ *listInput) (*listResponse, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("coding log service is not configured")
	}
	rows, err := h.service.List(ctx, p.ID)
	if err != nil {
		return nil, apiError(err)
	}
	out := &listResponse{Body: []CodingLogResponse{}}
	for _, v := range rows {
		out.Body = append(out.Body, toResponse(v))
	}
	return out, nil
}
func (h *Handler) get(ctx context.Context, in *idInput) (*response, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("coding log service is not configured")
	}
	v, err := h.service.Get(ctx, in.ID, p.ID)
	if err != nil {
		return nil, apiError(err)
	}
	return &response{toResponse(v)}, nil
}
func (h *Handler) create(ctx context.Context, in *createInput) (*response, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("coding log service is not configured")
	}
	d, err := ParseDate(in.Body.SolvedDate)
	if err != nil {
		return nil, apiError(err)
	}
	v, err := h.service.Create(ctx, CodingLog{ProblemURL: in.Body.ProblemURL, SolvedDate: d, Memo: in.Body.Memo}, p.ID)
	if err != nil {
		return nil, apiError(err)
	}
	return &response{toResponse(v)}, nil
}
func (h *Handler) update(ctx context.Context, in *updateInput) (*response, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("coding log service is not configured")
	}
	d, err := ParseDate(in.Body.SolvedDate)
	if err != nil {
		return nil, apiError(err)
	}
	v, err := h.service.Update(ctx, CodingLog{ID: in.ID, ProblemURL: in.Body.ProblemURL, SolvedDate: d, Memo: in.Body.Memo}, in.Body.Version, p.ID)
	if err != nil {
		return nil, apiError(err)
	}
	return &response{toResponse(v)}, nil
}
func (h *Handler) delete(ctx context.Context, in *idInput) (*struct{}, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("coding log service is not configured")
	}
	if err := h.service.Delete(ctx, in.ID, p.ID); err != nil {
		return nil, apiError(err)
	}
	return nil, nil
}
func apiError(err error) error {
	switch {
	case errors.Is(err, ErrInvalid):
		return huma.Error400BadRequest("invalid coding log data")
	case errors.Is(err, ErrNotFound):
		return huma.Error404NotFound("coding log not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("coding log has been updated; reload and retry")
	default:
		slog.Error("manage coding log", "err", err)
		return huma.Error500InternalServerError("could not manage coding log")
	}
}
func toResponse(v CodingLog) CodingLogResponse {
	return CodingLogResponse{ID: v.ID, ProblemURL: v.ProblemURL, SolvedDate: v.SolvedDate.Format("2006-01-02"), Memo: v.Memo, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, CreatedBy: v.CreatedBy, UpdatedBy: v.UpdatedBy, Version: v.Version}
}
