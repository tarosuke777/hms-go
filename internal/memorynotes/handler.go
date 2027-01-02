package memorynotes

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

type memoryNoteFields struct {
	Kind    string  `json:"kind" doc:"Memory note kind" enum:"RECALL,IMAGINE"`
	Title   string  `json:"title"`
	Cue     *string `json:"cue,omitempty"`
	Body    string  `json:"body"`
	Version int     `json:"version,omitempty"`
}

type listInput struct {
	Kind string `query:"kind" required:"false" doc:"Filter by memory note kind" enum:"RECALL,IMAGINE"`
}
type getInput struct {
	ID int `path:"id"`
}
type createInput struct{ Body memoryNoteFields }
type updateInput struct {
	ID   int `path:"id"`
	Body memoryNoteFields
}
type output struct{ Body MemoryNote }
type listOutput struct{ Body []MemoryNote }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listMemoryNotes", Method: http.MethodGet, Path: "/api/memory-notes", Tags: []string{"Memory Notes"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getMemoryNote", Method: http.MethodGet, Path: "/api/memory-notes/{id}", Tags: []string{"Memory Notes"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createMemoryNote", Method: http.MethodPost, Path: "/api/memory-notes", Tags: []string{"Memory Notes"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateMemoryNote", Method: http.MethodPut, Path: "/api/memory-notes/{id}", Tags: []string{"Memory Notes"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteMemoryNote", Method: http.MethodDelete, Path: "/api/memory-notes/{id}", Tags: []string{"Memory Notes"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}

func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("memory note service is not configured")
	}
	return p.ID, nil
}

func (h *Handler) list(c context.Context, in *listInput) (*listOutput, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.List(c, u, in.Kind)
	if e != nil {
		return nil, memoryNoteError(e)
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
		return nil, memoryNoteError(e)
	}
	return &output{v}, nil
}

func (h *Handler) create(c context.Context, in *createInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	note := MemoryNote{Kind: in.Body.Kind, Title: in.Body.Title, Cue: in.Body.Cue, Body: in.Body.Body}
	v, e := h.s.Save(c, note, u)
	if e != nil {
		return nil, memoryNoteError(e)
	}
	return &output{v}, nil
}

func (h *Handler) update(c context.Context, in *updateInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	note := MemoryNote{ID: in.ID, Kind: in.Body.Kind, Title: in.Body.Title, Cue: in.Body.Cue, Body: in.Body.Body, Version: in.Body.Version}
	v, e := h.s.Save(c, note, u)
	if e != nil {
		return nil, memoryNoteError(e)
	}
	return &output{v}, nil
}

func (h *Handler) delete(c context.Context, in *getInput) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, memoryNoteError(e)
	}
	return nil, nil
}

func memoryNoteError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid memory note data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("memory note not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("memory note has been updated; reload and retry")
	default:
		slog.Error("manage memory note", "err", e)
		return huma.Error500InternalServerError("could not manage memory note")
	}
}
