package artists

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

type ListOutput struct {
	Body []ArtistResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Artist ID"`
}

type CreateInput struct {
	Body struct {
		Name string `json:"name" doc:"Artist name" minLength:"1" maxLength:"50"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Artist ID"`
	Body struct {
		Name    string `json:"name" doc:"Artist name" minLength:"1" maxLength:"50"`
		Version int    `json:"version" doc:"Current entity version"`
	}
}

type ArtistResponse struct {
	ID        int       `json:"id" doc:"Artist ID"`
	Name      string    `json:"name" doc:"Artist name"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type ArtistOutput struct {
	Body ArtistResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listArtists",
		Method:      http.MethodGet,
		Path:        "/api/artists",
		Summary:     "List the authenticated user's artists",
		Tags:        []string{"Artists"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getArtist",
		Method:      http.MethodGet,
		Path:        "/api/artists/{id}",
		Summary:     "Get an artist owned by the authenticated user",
		Tags:        []string{"Artists"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createArtist",
		Method:        http.MethodPost,
		Path:          "/api/artists",
		Summary:       "Register an artist for the authenticated user",
		Tags:          []string{"Artists"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateArtist",
		Method:      http.MethodPut,
		Path:        "/api/artists/{id}",
		Summary:     "Update an artist owned by the authenticated user",
		Tags:        []string{"Artists"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteArtist",
		Method:        http.MethodDelete,
		Path:          "/api/artists/{id}",
		Summary:       "Delete an artist owned by the authenticated user",
		Tags:          []string{"Artists"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{400, 401, 404, 500, 503},
		Security:      security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("artist service is not configured")
	}
	artists, err := h.service.List(ctx, principal.ID)
	if err != nil {
		slog.Error("list artists", "err", err)
		return nil, huma.Error500InternalServerError("could not list artists")
	}
	output := &ListOutput{Body: make([]ArtistResponse, 0, len(artists))}
	for _, artist := range artists {
		output.Body = append(output.Body, toResponse(artist))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*ArtistOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("artist service is not configured")
	}
	artist, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, artistError(err)
	}
	return &ArtistOutput{Body: toResponse(artist)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*ArtistOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("artist service is not configured")
	}
	artist, err := h.service.Create(ctx, request.Body.Name, principal.ID)
	if err != nil {
		return nil, artistError(err)
	}
	return &ArtistOutput{Body: toResponse(artist)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*ArtistOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("artist service is not configured")
	}
	artist, err := h.service.Update(ctx, request.ID, request.Body.Name, request.Body.Version, principal.ID)
	if err != nil {
		return nil, artistError(err)
	}
	return &ArtistOutput{Body: toResponse(artist)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("artist service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, artistError(err)
	}
	return nil, nil
}

func artistError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidArtist):
		return huma.Error400BadRequest("invalid artist data")
	case errors.Is(err, ErrArtistNotFound):
		return huma.Error404NotFound("artist not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("artist has been updated; reload and retry")
	default:
		slog.Error("manage artist", "err", err)
		return huma.Error500InternalServerError("could not manage artist")
	}
}

func toResponse(artist Artist) ArtistResponse {
	return ArtistResponse{
		ID:        artist.ID,
		Name:      artist.Name,
		CreatedAt: artist.CreatedAt,
		UpdatedAt: artist.UpdatedAt,
		CreatedBy: artist.CreatedBy,
		UpdatedBy: artist.UpdatedBy,
		Version:   artist.Version,
	}
}
