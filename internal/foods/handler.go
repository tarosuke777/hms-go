package foods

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

type foodFields struct {
	Name     string  `json:"name"`
	Calories float64 `json:"caloriesKcal"`
	Protein  float64 `json:"proteinG"`
	Fat      float64 `json:"fatG"`
	Carbs    float64 `json:"carbsG"`
	Version  int     `json:"version,omitempty"`
}
type listInput struct{}
type getInput struct {
	ID int `path:"id"`
}
type createInput struct{ Body foodFields }
type updateInput struct {
	ID   int `path:"id"`
	Body foodFields
}
type output struct{ Body Food }
type listOutput struct{ Body []Food }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listFoods", Method: http.MethodGet, Path: "/api/foods", Tags: []string{"Foods"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getFood", Method: http.MethodGet, Path: "/api/foods/{id}", Tags: []string{"Foods"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createFood", Method: http.MethodPost, Path: "/api/foods", Tags: []string{"Foods"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateFood", Method: http.MethodPut, Path: "/api/foods/{id}", Tags: []string{"Foods"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteFood", Method: http.MethodDelete, Path: "/api/foods/{id}", Tags: []string{"Foods"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}
func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("food service is not configured")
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
		return nil, foodError(e)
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
		return nil, foodError(e)
	}
	return &output{v}, nil
}
func (h *Handler) create(c context.Context, in *createInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	f := Food{Name: in.Body.Name, CaloriesKcal: in.Body.Calories, ProteinG: in.Body.Protein, FatG: in.Body.Fat, CarbsG: in.Body.Carbs}
	v, e := h.s.Save(c, f, u)
	if e != nil {
		return nil, foodError(e)
	}
	return &output{v}, nil
}
func (h *Handler) update(c context.Context, in *updateInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	f := Food{ID: in.ID, Name: in.Body.Name, CaloriesKcal: in.Body.Calories, ProteinG: in.Body.Protein, FatG: in.Body.Fat, CarbsG: in.Body.Carbs, Version: in.Body.Version}
	v, e := h.s.Save(c, f, u)
	if e != nil {
		return nil, foodError(e)
	}
	return &output{v}, nil
}
func (h *Handler) delete(c context.Context, in *getInput) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, foodError(e)
	}
	return nil, nil
}
func foodError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid food data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("food not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("food has been updated; reload and retry")
	default:
		slog.Error("manage food", "err", e)
		return huma.Error500InternalServerError("could not manage food")
	}
}
