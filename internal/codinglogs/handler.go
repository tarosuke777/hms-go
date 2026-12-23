package codinglogs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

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
