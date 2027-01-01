package timelogs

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
	Date shared.OptionalParam[string] `query:"logDate"`
}
type dailySummaryIn struct {
	StartDate shared.OptionalParam[string] `query:"startDate" doc:"Inclusive start date (YYYY-MM-DD)"`
	EndDate   shared.OptionalParam[string] `query:"endDate" doc:"Inclusive end date (YYYY-MM-DD)"`
}
type pathIn struct {
	ID int `path:"id"`
}
type timeLogFields struct {
	CategoryID int     `json:"categoryId"`
	LogDate    string  `json:"logDate"`
	Minutes    int     `json:"minutes"`
	Seconds    int     `json:"seconds,omitempty"`
	Memo       *string `json:"memo,omitempty"`
	Version    int     `json:"version,omitempty"`
}
type bodyIn struct{ Body timeLogFields }
type updateIn struct {
	ID   int `path:"id"`
	Body timeLogFields
}
type out struct{ Body TimeLog }
type listOut struct{ Body []TimeLog }
type dailySummaryOut struct{ Body []DailyTimeSummary }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listTimeLogs", Method: http.MethodGet, Path: "/api/time-logs", Tags: []string{"Time Logs"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "listTimeLogDailySummary", Method: http.MethodGet, Path: "/api/time-logs/daily-summary", Summary: "Aggregate daily time totals from time logs", Tags: []string{"Time Logs"}, Security: sec}, h.dailySummary)
	huma.Register(api, huma.Operation{OperationID: "getTimeLog", Method: http.MethodGet, Path: "/api/time-logs/{id}", Tags: []string{"Time Logs"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createTimeLog", Method: http.MethodPost, Path: "/api/time-logs", Tags: []string{"Time Logs"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateTimeLog", Method: http.MethodPut, Path: "/api/time-logs/{id}", Tags: []string{"Time Logs"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteTimeLog", Method: http.MethodDelete, Path: "/api/time-logs/{id}", Tags: []string{"Time Logs"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}

func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("time log service is not configured")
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
		return nil, timeLogError(e)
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
		return nil, timeLogError(e)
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
		return nil, timeLogError(e)
	}
	return &out{v}, nil
}

func makeTimeLog(b timeLogFields) TimeLog {
	return TimeLog{CategoryID: b.CategoryID, LogDate: b.LogDate, Minutes: b.Minutes, Seconds: b.Seconds, Memo: b.Memo, Version: b.Version}
}

func (h *Handler) create(c context.Context, in *bodyIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Save(c, makeTimeLog(in.Body), u)
	if e != nil {
		return nil, timeLogError(e)
	}
	return &out{v}, nil
}

func (h *Handler) update(c context.Context, in *updateIn) (*out, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	tl := makeTimeLog(in.Body)
	tl.ID = in.ID
	v, e := h.s.Save(c, tl, u)
	if e != nil {
		return nil, timeLogError(e)
	}
	return &out{v}, nil
}

func (h *Handler) delete(c context.Context, in *pathIn) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, timeLogError(e)
	}
	return nil, nil
}

func timeLogError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid time log data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("time log not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("time log has been updated; reload and retry")
	default:
		slog.Error("manage time log", "err", e)
		return huma.Error500InternalServerError("could not manage time log")
	}
}
