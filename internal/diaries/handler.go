package diaries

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
type GetInput struct {
	ID int `path:"id" doc:"Diary ID"`
}
type CreateInput struct{ Body DiaryBody }
type UpdateInput struct {
	ID   int `path:"id" doc:"Diary ID"`
	Body DiaryBodyWithVersion
}
type DiaryBody struct {
	DiaryDate     string  `json:"diaryDate"`
	TodoPlan      *string `json:"todoPlan,omitempty"`
	TodoActual    *string `json:"todoActual,omitempty"`
	FunPlan       *int    `json:"funPlan,omitempty"`
	FunActual     *int    `json:"funActual,omitempty"`
	CommentPlan   *string `json:"commentPlan,omitempty"`
	CommentActual *string `json:"commentActual,omitempty"`
}
type DiaryBodyWithVersion struct {
	DiaryBody
	Version int `json:"version"`
}
type Response struct {
	ID            int       `json:"diaryId"`
	DiaryDate     string    `json:"diaryDate"`
	TodoPlan      *string   `json:"todoPlan"`
	TodoActual    *string   `json:"todoActual"`
	FunPlan       *int      `json:"funPlan"`
	FunActual     *int      `json:"funActual"`
	CommentPlan   *string   `json:"commentPlan"`
	CommentActual *string   `json:"commentActual"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	CreatedBy     int       `json:"createdBy"`
	UpdatedBy     int       `json:"updatedBy"`
	Version       int       `json:"version"`
}
type ListOutput struct{ Body []Response }
type DiaryOutput struct{ Body Response }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }
func RegisterRoutes(api huma.API, h *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listDiaries", Method: http.MethodGet, Path: "/api/diaries", Summary: "List the authenticated user's diaries", Tags: []string{"Diaries"}, Errors: []int{401, 500, 503}, Security: security}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getDiary", Method: http.MethodGet, Path: "/api/diaries/{id}", Summary: "Get an owned diary", Tags: []string{"Diaries"}, Errors: []int{400, 401, 404, 500, 503}, Security: security}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createDiary", Method: http.MethodPost, Path: "/api/diaries", Summary: "Create a diary", Tags: []string{"Diaries"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 500, 503}, Security: security}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateDiary", Method: http.MethodPut, Path: "/api/diaries/{id}", Summary: "Update an owned diary", Tags: []string{"Diaries"}, Errors: []int{400, 401, 404, 409, 500, 503}, Security: security}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteDiary", Method: http.MethodDelete, Path: "/api/diaries/{id}", Summary: "Delete an owned diary", Tags: []string{"Diaries"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: security}, h.delete)
}
func (h *Handler) list(ctx context.Context, _ *struct{}) (*ListOutput, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.service.List(ctx, p.ID)
	if err != nil {
		return nil, diaryError(err)
	}
	out := &ListOutput{Body: make([]Response, 0, len(items))}
	for _, d := range items {
		out.Body = append(out.Body, response(d))
	}
	return out, nil
}
func (h *Handler) get(ctx context.Context, req *GetInput) (*DiaryOutput, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.service.Get(ctx, req.ID, p.ID)
	if err != nil {
		return nil, diaryError(err)
	}
	return &DiaryOutput{Body: response(d)}, nil
}
func (h *Handler) create(ctx context.Context, req *CreateInput) (*DiaryOutput, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	d, err := convert(req.Body.DiaryBody)
	if err != nil {
		return nil, diaryError(err)
	}
	d, err = h.service.Create(ctx, d, p.ID)
	if err != nil {
		return nil, diaryError(err)
	}
	return &DiaryOutput{Body: response(d)}, nil
}
func (h *Handler) update(ctx context.Context, req *UpdateInput) (*DiaryOutput, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	d, err := convert(req.Body.DiaryBody)
	if err != nil {
		return nil, diaryError(err)
	}
	d.ID = req.ID
	d, err = h.service.Update(ctx, d, req.Body.Version, p.ID)
	if err != nil {
		return nil, diaryError(err)
	}
	return &DiaryOutput{Body: response(d)}, nil
}
func (h *Handler) delete(ctx context.Context, req *GetInput) (*struct{}, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.Delete(ctx, req.ID, p.ID); err != nil {
		return nil, diaryError(err)
	}
	return nil, nil
}
func (h *Handler) principal(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return auth.Principal{}, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return auth.Principal{}, huma.Error503ServiceUnavailable("diary service is not configured")
	}
	return p, nil
}
func convert(b DiaryBody) (Diary, error) {
	date, err := time.Parse("2006-01-02", b.DiaryDate)
	if err != nil {
		return Diary{}, ErrInvalidDiary
	}
	return Diary{DiaryDate: date, TodoPlan: b.TodoPlan, TodoActual: b.TodoActual, FunPlan: b.FunPlan, FunActual: b.FunActual, CommentPlan: b.CommentPlan, CommentActual: b.CommentActual}, nil
}
func response(d Diary) Response {
	return Response{ID: d.ID, DiaryDate: d.DiaryDate.Format("2006-01-02"), TodoPlan: d.TodoPlan, TodoActual: d.TodoActual, FunPlan: d.FunPlan, FunActual: d.FunActual, CommentPlan: d.CommentPlan, CommentActual: d.CommentActual, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, CreatedBy: d.CreatedBy, UpdatedBy: d.UpdatedBy, Version: d.Version}
}
func diaryError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidDiary):
		return huma.Error400BadRequest("invalid diary data")
	case errors.Is(err, ErrDiaryNotFound):
		return huma.Error404NotFound("diary not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("diary has been updated; reload and retry")
	default:
		slog.Error("manage diary", "err", err)
		return huma.Error500InternalServerError("could not manage diary")
	}
}
