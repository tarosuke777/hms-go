package monthlyassetlogs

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
	TargetMonth shared.OptionalParam[string] `query:"targetMonth"`
}
type monthlySummaryIn struct {
	StartMonth shared.OptionalParam[string] `query:"startMonth" doc:"Inclusive start month (YYYY-MM)"`
	EndMonth   shared.OptionalParam[string] `query:"endMonth" doc:"Inclusive end month (YYYY-MM)"`
}
type pathIn struct {
	ID int `path:"id"`
}
type monthlyAssetLogFields struct {
	AssetItemID      int     `json:"assetItemId"`
	TargetMonth      string  `json:"targetMonth"`
	EvaluationAmount int64   `json:"evaluationAmount"`
	Memo             *string `json:"memo,omitempty"`
	Version          int     `json:"version,omitempty"`
}
type bodyIn struct{ Body monthlyAssetLogFields }
type updateIn struct {
	ID   int `path:"id"`
	Body monthlyAssetLogFields
}
type out struct{ Body MonthlyAssetLog }
type listOut struct{ Body []MonthlyAssetLog }
type monthlySummaryOut struct{ Body []MonthlyAssetSummary }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listMonthlyAssetLogs", Method: http.MethodGet, Path: "/api/monthly-asset-logs", Tags: []string{"Monthly Asset Logs"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "listMonthlyAssetLogSummary", Method: http.MethodGet, Path: "/api/monthly-asset-logs/monthly-summary", Summary: "Aggregate monthly asset totals from monthly asset logs", Tags: []string{"Monthly Asset Logs"}, Security: sec}, h.monthlySummary)
	huma.Register(api, huma.Operation{OperationID: "getMonthlyAssetLog", Method: http.MethodGet, Path: "/api/monthly-asset-logs/{id}", Tags: []string{"Monthly Asset Logs"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createMonthlyAssetLog", Method: http.MethodPost, Path: "/api/monthly-asset-logs", Tags: []string{"Monthly Asset Logs"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateMonthlyAssetLog", Method: http.MethodPut, Path: "/api/monthly-asset-logs/{id}", Tags: []string{"Monthly Asset Logs"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteMonthlyAssetLog", Method: http.MethodDelete, Path: "/api/monthly-asset-logs/{id}", Tags: []string{"Monthly Asset Logs"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}

func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("monthly asset log service is not configured")
	}
	return p.ID, nil
}

func (h *Handler) list(c context.Context, in *listIn) (*listOut, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	var m *string
	if in.TargetMonth.IsSet {
		m = &in.TargetMonth.Value
	}
	v, e := h.s.List(c, u, m)
	if e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return &listOut{v}, nil
}

func (h *Handler) monthlySummary(c context.Context, in *monthlySummaryIn) (*monthlySummaryOut, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	var startMonth, endMonth *string
	if in.StartMonth.IsSet {
		startMonth = &in.StartMonth.Value
	}
	if in.EndMonth.IsSet {
		endMonth = &in.EndMonth.Value
	}
	v, e := h.s.MonthlySummary(c, u, startMonth, endMonth)
	if e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return &monthlySummaryOut{v}, nil
}

func (h *Handler) get(c context.Context, in *pathIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Get(c, in.ID, u)
	if e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return &out{v}, nil
}

func makeMonthlyAssetLog(b monthlyAssetLogFields) MonthlyAssetLog {
	return MonthlyAssetLog{
		AssetItemID:      b.AssetItemID,
		TargetMonth:      b.TargetMonth,
		EvaluationAmount: b.EvaluationAmount,
		Memo:             b.Memo,
		Version:          b.Version,
	}
}

func (h *Handler) create(c context.Context, in *bodyIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Save(c, makeMonthlyAssetLog(in.Body), u)
	if e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return &out{v}, nil
}

func (h *Handler) update(c context.Context, in *updateIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	l := makeMonthlyAssetLog(in.Body)
	l.ID = in.ID
	v, e := h.s.Save(c, l, u)
	if e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return &out{v}, nil
}

func (h *Handler) delete(c context.Context, in *pathIn) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, monthlyAssetLogError(e)
	}
	return nil, nil
}

func monthlyAssetLogError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid monthly asset log data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("monthly asset log not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("monthly asset log has been updated; reload and retry")
	default:
		slog.Error("manage monthly asset log", "err", e)
		return huma.Error500InternalServerError("could not manage monthly asset log")
	}
}
