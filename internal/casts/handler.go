package casts

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

type Handler struct {
	service *Service
}

type ListInput struct{}
type ListOutput struct{ Body []CastResponse }
type GetInput struct {
	ID int `path:"id" doc:"Cast ID"`
}
type CreateInput struct {
	Body struct {
		Name string  `json:"name" doc:"Cast name" minLength:"1" maxLength:"50"`
		Link *string `json:"link,omitempty" doc:"Cast link" maxLength:"255"`
	}
}
type UpdateInput struct {
	ID   int `path:"id" doc:"Cast ID"`
	Body struct {
		Name    string  `json:"name" doc:"Cast name" minLength:"1" maxLength:"50"`
		Link    *string `json:"link,omitempty" doc:"Cast link" maxLength:"255"`
		Version int     `json:"version" doc:"Current entity version"`
	}
}
type CastResponse struct {
	ID        int       `json:"id" doc:"Cast ID"`
	Name      string    `json:"name" doc:"Cast name"`
	Link      *string   `json:"link" doc:"Cast link"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}
type CastOutput struct{ Body CastResponse }

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listCasts", Method: http.MethodGet, Path: "/api/casts",
		Summary: "List the authenticated user's casts", Tags: []string{"Casts"},
		Errors: []int{401, 500, 503}, Security: security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getCast", Method: http.MethodGet, Path: "/api/casts/{id}",
		Summary: "Get a cast owned by the authenticated user", Tags: []string{"Casts"},
		Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID: "createCast", Method: http.MethodPost, Path: "/api/casts",
		Summary: "Register a cast for the authenticated user", Tags: []string{"Casts"},
		DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 500, 503}, Security: security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateCast", Method: http.MethodPut, Path: "/api/casts/{id}",
		Summary: "Update a cast owned by the authenticated user", Tags: []string{"Casts"},
		Errors: []int{400, 401, 404, 409, 500, 503}, Security: security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID: "deleteCast", Method: http.MethodDelete, Path: "/api/casts/{id}",
		Summary: "Delete a cast owned by the authenticated user", Tags: []string{"Casts"},
		DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("cast service is not configured")
	}
	items, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, castError(err)
	}
	output := &ListOutput{Body: make([]CastResponse, 0, len(items))}
	for _, item := range items {
		output.Body = append(output.Body, toResponse(item))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*CastOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("cast service is not configured")
	}
	item, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, castError(err)
	}
	return &CastOutput{Body: toResponse(item)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*CastOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("cast service is not configured")
	}
	item, err := h.service.Create(ctx, request.Body.Name, request.Body.Link, principal.ID)
	if err != nil {
		return nil, castError(err)
	}
	return &CastOutput{Body: toResponse(item)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*CastOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("cast service is not configured")
	}
	body := request.Body
	item, err := h.service.Update(ctx, request.ID, body.Name, body.Link, body.Version, principal.ID)
	if err != nil {
		return nil, castError(err)
	}
	return &CastOutput{Body: toResponse(item)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("cast service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, castError(err)
	}
	return nil, nil
}

func castError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCast):
		return huma.Error400BadRequest("invalid cast data")
	case errors.Is(err, ErrCastNotFound):
		return huma.Error404NotFound("cast not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("cast has been updated; reload and retry")
	default:
		slog.Error("manage cast", "err", err)
		return huma.Error500InternalServerError("could not manage cast")
	}
}

func toResponse(item Cast) CastResponse {
	return CastResponse{
		ID: item.ID, Name: item.Name, Link: item.Link,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		CreatedBy: item.CreatedBy, UpdatedBy: item.UpdatedBy, Version: item.Version,
	}
}
