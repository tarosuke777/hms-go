package meallogs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
	"hms/internal/shared"
)

type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s} }

type listIn struct {
	Date shared.OptionalParam[string] `query:"eatenDate"`
}
type dailySummaryIn struct {
	StartDate shared.OptionalParam[string] `query:"startDate" doc:"Inclusive start date (YYYY-MM-DD)"`
	EndDate   shared.OptionalParam[string] `query:"endDate" doc:"Inclusive end date (YYYY-MM-DD)"`
}
type pathIn struct {
	ID int `path:"id"`
}
type mealFields struct {
	EatenDate string  `json:"eatenDate"`
	MealType  *string `json:"mealType,omitempty" doc:"Meal type" enum:"breakfast,lunch,dinner,snack"`
	FoodID    int     `json:"foodId"`
	Note      *string `json:"note,omitempty"`
	Version   int     `json:"version,omitempty"`
}
type bodyIn struct{ Body mealFields }
type updateIn struct {
	ID   int `path:"id"`
	Body mealFields
}
type out struct{ Body MealLog }
type listOut struct{ Body []MealLog }
type dailySummaryOut struct{ Body []DailyNutritionSummary }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listMealLogs", Method: http.MethodGet, Path: "/api/meal-logs", Tags: []string{"Meal Logs"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "listMealLogDailySummary", Method: http.MethodGet, Path: "/api/meal-logs/daily-summary", Summary: "Aggregate daily nutrition totals from meal logs", Tags: []string{"Meal Logs"}, Security: sec}, h.dailySummary)
	huma.Register(api, huma.Operation{OperationID: "getMealLog", Method: http.MethodGet, Path: "/api/meal-logs/{id}", Tags: []string{"Meal Logs"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createMealLog", Method: http.MethodPost, Path: "/api/meal-logs", Tags: []string{"Meal Logs"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateMealLog", Method: http.MethodPut, Path: "/api/meal-logs/{id}", Tags: []string{"Meal Logs"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteMealLog", Method: http.MethodDelete, Path: "/api/meal-logs/{id}", Tags: []string{"Meal Logs"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}
func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("meal log service is not configured")
	}
	return p.ID, nil
}
func (h *Handler) list(c context.Context, in *listIn) (*listOut, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	var d *string
	if in.Date.IsSet {
		d = &in.Date.Value
	}
	v, e := h.s.List(c, u, d)
	if e != nil {
		return nil, mealError(e)
	}
	return &listOut{v}, nil
}
func (h *Handler) dailySummary(c context.Context, in *dailySummaryIn) (*dailySummaryOut, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	var startDate, endDate *string
	if in.StartDate.IsSet {
		startDate = &in.StartDate.Value
	}
	if in.EndDate.IsSet {
		endDate = &in.EndDate.Value
	}
	v, e := h.s.DailySummary(c, u, startDate, endDate)
	if e != nil {
		return nil, mealError(e)
	}
	return &dailySummaryOut{v}, nil
}
func (h *Handler) get(c context.Context, in *pathIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Get(c, in.ID, u)
	if e != nil {
		return nil, mealError(e)
	}
	return &out{v}, nil
}
func makeMeal(b mealFields) MealLog {
	return MealLog{EatenDate: b.EatenDate, MealType: b.MealType, FoodID: b.FoodID, Note: b.Note, Version: b.Version}
}
func (h *Handler) create(c context.Context, in *bodyIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Save(c, makeMeal(in.Body), u)
	if e != nil {
		return nil, mealError(e)
	}
	return &out{v}, nil
}
func (h *Handler) update(c context.Context, in *updateIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	m := makeMeal(in.Body)
	m.ID = in.ID
	v, e := h.s.Save(c, m, u)
	if e != nil {
		return nil, mealError(e)
	}
	return &out{v}, nil
}
func (h *Handler) delete(c context.Context, in *pathIn) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, mealError(e)
	}
	return nil, nil
}
func mealError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid meal log data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("meal log not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("meal log has been updated; reload and retry")
	default:
		slog.Error("manage meal log", "err", e)
		return huma.Error500InternalServerError("could not manage meal log")
	}
}
