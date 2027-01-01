package timecategories

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s} }

type timeCategoryFields struct {
	Name      string `json:"name"`
	GroupCode string `json:"groupCode" doc:"Category group code" enum:"advance,condition,leisure"`
	Version   int    `json:"version,omitempty"`
}

type listInput struct{}
type getInput struct {
	ID int `path:"id"`
}
type createInput struct{ Body timeCategoryFields }
type updateInput struct {
	ID   int `path:"id"`
	Body timeCategoryFields
}
type output struct{ Body TimeCategory }
type listOutput struct{ Body []TimeCategory }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listTimeCategories", Method: http.MethodGet, Path: "/api/time-categories", Tags: []string{"Time Categories"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getTimeCategory", Method: http.MethodGet, Path: "/api/time-categories/{id}", Tags: []string{"Time Categories"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createTimeCategory", Method: http.MethodPost, Path: "/api/time-categories", Tags: []string{"Time Categories"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateTimeCategory", Method: http.MethodPut, Path: "/api/time-categories/{id}", Tags: []string{"Time Categories"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteTimeCategory", Method: http.MethodDelete, Path: "/api/time-categories/{id}", Tags: []string{"Time Categories"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}

func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("time category service is not configured")
	}
	return p.ID, nil
}

func (h *Handler) list(c context.Context, _ *listInput) (*listOutput, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.List(c, u)
	if e != nil {
		return nil, timeCategoryError(e)
	}
	return &listOutput{v}, nil
}

func (h *Handler) get(c context.Context, in *getInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Get(c, in.ID, u)
	if e != nil {
		return nil, timeCategoryError(e)
	}
	return &output{v}, nil
}

func (h *Handler) create(c context.Context, in *createInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	tc := TimeCategory{Name: in.Body.Name, GroupCode: in.Body.GroupCode}
	v, e := h.s.Save(c, tc, u)
	if e != nil {
		return nil, timeCategoryError(e)
	}
	return &output{v}, nil
}

func (h *Handler) update(c context.Context, in *updateInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	tc := TimeCategory{ID: in.ID, Name: in.Body.Name, GroupCode: in.Body.GroupCode, Version: in.Body.Version}
	v, e := h.s.Save(c, tc, u)
	if e != nil {
		return nil, timeCategoryError(e)
	}
	return &output{v}, nil
}

func (h *Handler) delete(c context.Context, in *getInput) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, timeCategoryError(e)
	}
	return nil, nil
}

func timeCategoryError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid time category data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("time category not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("time category has been updated; reload and retry")
	default:
		slog.Error("manage time category", "err", e)
		return huma.Error500InternalServerError("could not manage time category")
	}
}
