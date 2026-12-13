package music

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

type Handler struct {
	service *Service
}

type optionalIntParameter struct {
	Value int
	IsSet bool
}

func (p optionalIntParameter) Schema(registry huma.Registry) *huma.Schema {
	return huma.SchemaFromType(registry, reflect.TypeOf(p.Value))
}

func (p *optionalIntParameter) Receiver() reflect.Value {
	return reflect.ValueOf(p).Elem().Field(0)
}

func (p *optionalIntParameter) OnParamSet(isSet bool, _ any) {
	p.IsSet = isSet
}

type ListInput struct {
	ArtistID optionalIntParameter `query:"artistId" doc:"Filter by associated artist ID"`
}

type ListOutput struct {
	Body []MusicResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Music ID"`
}

type CreateInput struct {
	Body struct {
		Name     string `json:"name" doc:"Music name" minLength:"1" maxLength:"50"`
		ArtistID *int   `json:"artistId,omitempty" doc:"Associated artist ID"`
		Link     string `json:"link,omitempty" doc:"Music link" maxLength:"255"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Music ID"`
	Body struct {
		Name     string `json:"name" doc:"Music name" minLength:"1" maxLength:"50"`
		ArtistID *int   `json:"artistId,omitempty" doc:"Associated artist ID"`
		Link     string `json:"link,omitempty" doc:"Music link" maxLength:"255"`
		Version  int    `json:"version" doc:"Current entity version"`
	}
}

type MusicResponse struct {
	ID        int       `json:"id" doc:"Music ID"`
	Name      string    `json:"name" doc:"Music name"`
	ArtistID  *int      `json:"artistId" doc:"Associated artist ID"`
	Link      *string   `json:"link" doc:"Music link"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type MusicOutput struct {
	Body MusicResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listMusic",
		Method:      http.MethodGet,
		Path:        "/api/music",
		Summary:     "List the authenticated user's music, optionally filtered by artist",
		Tags:        []string{"Music"},
		Errors:      []int{400, 401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getMusic",
		Method:      http.MethodGet,
		Path:        "/api/music/{id}",
		Summary:     "Get music owned by the authenticated user",
		Tags:        []string{"Music"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createMusic",
		Method:        http.MethodPost,
		Path:          "/api/music",
		Summary:       "Register music for the authenticated user",
		Tags:          []string{"Music"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateMusic",
		Method:      http.MethodPut,
		Path:        "/api/music/{id}",
		Summary:     "Update music owned by the authenticated user",
		Tags:        []string{"Music"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteMusic",
		Method:        http.MethodDelete,
		Path:          "/api/music/{id}",
		Summary:       "Delete music owned by the authenticated user",
		Tags:          []string{"Music"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{400, 401, 404, 500, 503},
		Security:      security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, request *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("music service is not configured")
	}
	var artistID *int
	if request.ArtistID.IsSet {
		artistID = &request.ArtistID.Value
	}
	items, err := h.service.List(ctx, principal.ID, artistID)
	if err != nil {
		return nil, musicError(err)
	}
	output := &ListOutput{Body: make([]MusicResponse, 0, len(items))}
	for _, item := range items {
		output.Body = append(output.Body, toResponse(item))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*MusicOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("music service is not configured")
	}
	item, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, musicError(err)
	}
	return &MusicOutput{Body: toResponse(item)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*MusicOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("music service is not configured")
	}
	item, err := h.service.Create(ctx, request.Body.Name, request.Body.ArtistID, request.Body.Link, principal.ID)
	if err != nil {
		return nil, musicError(err)
	}
	return &MusicOutput{Body: toResponse(item)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*MusicOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("music service is not configured")
	}
	item, err := h.service.Update(
		ctx,
		request.ID,
		request.Body.Name,
		request.Body.ArtistID,
		request.Body.Link,
		request.Body.Version,
		principal.ID,
	)
	if err != nil {
		return nil, musicError(err)
	}
	return &MusicOutput{Body: toResponse(item)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("music service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, musicError(err)
	}
	return nil, nil
}

func musicError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidMusic):
		return huma.Error400BadRequest("invalid music data")
	case errors.Is(err, ErrMusicNotFound):
		return huma.Error404NotFound("music not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("music has been updated; reload and retry")
	default:
		slog.Error("manage music", "err", err)
		return huma.Error500InternalServerError("could not manage music")
	}
}

func toResponse(item Music) MusicResponse {
	return MusicResponse{
		ID:        item.ID,
		Name:      item.Name,
		ArtistID:  item.ArtistID,
		Link:      item.Link,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
		CreatedBy: item.CreatedBy,
		UpdatedBy: item.UpdatedBy,
		Version:   item.Version,
	}
}
