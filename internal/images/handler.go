package images

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
	"hms/internal/shared"
)

type Handler struct{ service *Service }
type ListInput struct {
	Genre shared.OptionalParam[string] `query:"genre" doc:"Filter by image genre: photo or illust"`
}
type GetInput struct {
	ID int `path:"id" doc:"Image ID"`
}
type CreateInput struct {
	Body struct {
		Genre    *string `json:"genre,omitempty" doc:"Image genre: photo or illust"`
		Name     *string `json:"name,omitempty" doc:"Image name"`
		FileName string  `json:"fileName" doc:"Stored file name" minLength:"1" maxLength:"255"`
	}
}
type UpdateInput struct {
	ID   int `path:"id" doc:"Image ID"`
	Body struct {
		Genre   *string `json:"genre,omitempty" doc:"Image genre: photo or illust"`
		Name    *string `json:"name,omitempty" doc:"Image name"`
		Version int     `json:"version" doc:"Current entity version"`
	}
}
type ImageResponse struct {
	ID        int       `json:"id"`
	Genre     *string   `json:"genre"`
	Name      *string   `json:"name"`
	FileName  string    `json:"fileName"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}
type ListOutput struct{ Body []ImageResponse }
type ImageOutput struct{ Body ImageResponse }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }
func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listImages", Method: http.MethodGet, Path: "/api/images", Summary: "List the authenticated user's images, optionally filtered by genre", Tags: []string{"Images"}, Errors: []int{400, 401, 500, 503}, Security: security}, handler.list)
	huma.Register(api, huma.Operation{OperationID: "getImage", Method: http.MethodGet, Path: "/api/images/{id}", Summary: "Get an image owned by the authenticated user", Tags: []string{"Images"}, Errors: []int{400, 401, 404, 500, 503}, Security: security}, handler.get)
	huma.Register(api, huma.Operation{OperationID: "createImage", Method: http.MethodPost, Path: "/api/images", Summary: "Register an image for the authenticated user", Tags: []string{"Images"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 500, 503}, Security: security}, handler.create)
	huma.Register(api, huma.Operation{OperationID: "updateImage", Method: http.MethodPut, Path: "/api/images/{id}", Summary: "Update an image genre and name", Tags: []string{"Images"}, Errors: []int{400, 401, 404, 409, 500, 503}, Security: security}, handler.update)
	huma.Register(api, huma.Operation{OperationID: "deleteImage", Method: http.MethodDelete, Path: "/api/images/{id}", Summary: "Delete an image owned by the authenticated user", Tags: []string{"Images"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: security}, handler.delete)
}
func (h *Handler) list(ctx context.Context, req *ListInput) (*ListOutput, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("image service is not configured")
	}
	var genre *string
	if req.Genre.IsSet {
		genre = &req.Genre.Value
	}
	items, err := h.service.List(ctx, genre, p.ID)
	if err != nil {
		if errors.Is(err, ErrInvalidImage) {
			return nil, huma.Error400BadRequest("invalid image genre")
		}
		slog.Error("list images", "err", err)
		return nil, huma.Error500InternalServerError("could not list images")
	}
	out := &ListOutput{Body: make([]ImageResponse, 0, len(items))}
	for _, item := range items {
		out.Body = append(out.Body, toResponse(item))
	}
	return out, nil
}
func (h *Handler) get(ctx context.Context, req *GetInput) (*ImageOutput, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("image service is not configured")
	}
	item, err := h.service.Get(ctx, req.ID, p.ID)
	if err != nil {
		return nil, imageError(err)
	}
	return &ImageOutput{Body: toResponse(item)}, nil
}
func (h *Handler) create(ctx context.Context, req *CreateInput) (*ImageOutput, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("image service is not configured")
	}
	item, err := h.service.Create(ctx, req.Body.FileName, req.Body.Genre, req.Body.Name, p.ID)
	if err != nil {
		return nil, imageError(err)
	}
	return &ImageOutput{Body: toResponse(item)}, nil
}
func (h *Handler) update(ctx context.Context, req *UpdateInput) (*ImageOutput, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("image service is not configured")
	}
	item, err := h.service.Update(ctx, req.ID, req.Body.Genre, req.Body.Name, req.Body.Version, p.ID)
	if err != nil {
		return nil, imageError(err)
	}
	return &ImageOutput{Body: toResponse(item)}, nil
}
func (h *Handler) delete(ctx context.Context, req *GetInput) (*struct{}, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("image service is not configured")
	}
	if err := h.service.Delete(ctx, req.ID, p.ID); err != nil {
		return nil, imageError(err)
	}
	return nil, nil
}
func imageError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidImage):
		return huma.Error400BadRequest("invalid image data")
	case errors.Is(err, ErrImageNotFound):
		return huma.Error404NotFound("image not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("image has been updated; reload and retry")
	default:
		slog.Error("manage image", "err", err)
		return huma.Error500InternalServerError("could not manage image")
	}
}
func toResponse(item Image) ImageResponse {
	return ImageResponse{ID: item.ID, Genre: item.Genre, Name: item.Name, FileName: item.FileName, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, CreatedBy: item.CreatedBy, UpdatedBy: item.UpdatedBy, Version: item.Version}
}
