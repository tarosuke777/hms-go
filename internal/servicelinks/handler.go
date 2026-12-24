package servicelinks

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
type ListInput struct{}
type ListOutput struct{ Body []ServiceLinkResponse }
type GetInput struct {
	ID int `path:"id" doc:"Service link ID"`
}
type CreateInput struct {
	Body struct {
		Title       string  `json:"title" doc:"Service title" minLength:"1" maxLength:"100"`
		Description *string `json:"description,omitempty" doc:"Service description"`
		URL         string  `json:"url" doc:"Service URL" minLength:"1" maxLength:"512"`
	}
}
type UpdateInput struct {
	ID   int `path:"id" doc:"Service link ID"`
	Body struct {
		Title       string  `json:"title" doc:"Service title" minLength:"1" maxLength:"100"`
		Description *string `json:"description,omitempty" doc:"Service description"`
		URL         string  `json:"url" doc:"Service URL" minLength:"1" maxLength:"512"`
		Version     int     `json:"version" doc:"Current entity version"`
	}
}
type ServiceLinkResponse struct {
	ID          int       `json:"id" doc:"Service link ID"`
	Title       string    `json:"title" doc:"Service title"`
	Description *string   `json:"description" doc:"Service description"`
	URL         string    `json:"url" doc:"Service URL"`
	CreatedAt   time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt   time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy   int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy   int       `json:"updatedBy" doc:"Last updating user ID"`
	Version     int       `json:"version" doc:"Optimistic locking version"`
}
type Output struct{ Body ServiceLinkResponse }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listServiceLinks", Method: http.MethodGet, Path: "/api/service-links", Summary: "List the authenticated user's service links", Tags: []string{"Service Links"}, Errors: []int{401, 500, 503}, Security: security}, handler.list)
	huma.Register(api, huma.Operation{OperationID: "getServiceLink", Method: http.MethodGet, Path: "/api/service-links/{id}", Summary: "Get a service link owned by the authenticated user", Tags: []string{"Service Links"}, Errors: []int{400, 401, 404, 500, 503}, Security: security}, handler.get)
	huma.Register(api, huma.Operation{OperationID: "createServiceLink", Method: http.MethodPost, Path: "/api/service-links", Summary: "Create a service link for the authenticated user", Tags: []string{"Service Links"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 500, 503}, Security: security}, handler.create)
	huma.Register(api, huma.Operation{OperationID: "updateServiceLink", Method: http.MethodPut, Path: "/api/service-links/{id}", Summary: "Update a service link owned by the authenticated user", Tags: []string{"Service Links"}, Errors: []int{400, 401, 404, 409, 500, 503}, Security: security}, handler.update)
	huma.Register(api, huma.Operation{OperationID: "deleteServiceLink", Method: http.MethodDelete, Path: "/api/service-links/{id}", Summary: "Delete a service link owned by the authenticated user", Tags: []string{"Service Links"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: security}, handler.delete)
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	links, err := h.service.List(ctx, p.ID)
	if err != nil {
		return nil, serviceLinkError(err)
	}
	out := &ListOutput{Body: make([]ServiceLinkResponse, 0, len(links))}
	for _, link := range links {
		out.Body = append(out.Body, toResponse(link))
	}
	return out, nil
}
func (h *Handler) get(ctx context.Context, req *GetInput) (*Output, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	link, err := h.service.Get(ctx, req.ID, p.ID)
	if err != nil {
		return nil, serviceLinkError(err)
	}
	return &Output{Body: toResponse(link)}, nil
}
func (h *Handler) create(ctx context.Context, req *CreateInput) (*Output, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	link, err := h.service.Create(ctx, req.Body.Title, req.Body.Description, req.Body.URL, p.ID)
	if err != nil {
		return nil, serviceLinkError(err)
	}
	return &Output{Body: toResponse(link)}, nil
}
func (h *Handler) update(ctx context.Context, req *UpdateInput) (*Output, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	link, err := h.service.Update(ctx, req.ID, req.Body.Title, req.Body.Description, req.Body.URL, req.Body.Version, p.ID)
	if err != nil {
		return nil, serviceLinkError(err)
	}
	return &Output{Body: toResponse(link)}, nil
}
func (h *Handler) delete(ctx context.Context, req *GetInput) (*struct{}, error) {
	p, err := h.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.Delete(ctx, req.ID, p.ID); err != nil {
		return nil, serviceLinkError(err)
	}
	return nil, nil
}
func (h *Handler) principal(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return auth.Principal{}, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return auth.Principal{}, huma.Error503ServiceUnavailable("service link service is not configured")
	}
	return p, nil
}
func serviceLinkError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidServiceLink):
		return huma.Error400BadRequest("invalid service link data")
	case errors.Is(err, ErrServiceLinkNotFound):
		return huma.Error404NotFound("service link not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("service link has been updated; reload and retry")
	default:
		slog.Error("manage service link", "err", err)
		return huma.Error500InternalServerError("could not manage service link")
	}
}
func toResponse(link ServiceLink) ServiceLinkResponse {
	return ServiceLinkResponse{ID: link.ID, Title: link.Title, Description: link.Description, URL: link.URL, CreatedAt: link.CreatedAt, UpdatedAt: link.UpdatedAt, CreatedBy: link.CreatedBy, UpdatedBy: link.UpdatedBy, Version: link.Version}
}
