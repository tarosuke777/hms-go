package gamevideos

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

type Handler struct {
	service *Service
}

type ListInput struct {
	Page  int                          `query:"page" doc:"Zero-based page number" default:"0" minimum:"0"`
	Size  int                          `query:"size" doc:"Page size (1-100)" default:"10" minimum:"1" maximum:"100"`
	Title shared.OptionalParam[string] `query:"title" doc:"Filter by exact title"`
	Name  shared.OptionalParam[string] `query:"name" doc:"Filter by exact name"`
}
type ListOutput struct{ Body Page }
type TitlesOutput struct{ Body []string }
type NamesInput struct {
	Title shared.OptionalParam[string] `query:"title" doc:"Filter names by exact title"`
}
type NamesOutput struct{ Body []string }
type MaxFileCreatedAtOutput struct {
	Body struct {
		FileCreatedAt *time.Time `json:"fileCreatedAt"`
	}
}
type MapOutput struct{ Body map[int64]string }
type GetInput struct {
	ID int64 `path:"id" doc:"Game video ID"`
}
type GetOutput struct{ Body Form }
type CreateInput struct {
	Body struct {
		Title         string    `json:"title" doc:"Game video title" minLength:"1" maxLength:"255"`
		Name          *string   `json:"name,omitempty" doc:"Optional game video name" maxLength:"255"`
		FileName      string    `json:"fileName" doc:"Video file name" minLength:"1" maxLength:"255"`
		FileCreatedAt time.Time `json:"fileCreatedAt" doc:"File creation time"`
	}
}
type UpdateInput struct {
	ID   int64 `path:"id" doc:"Game video ID"`
	Body struct {
		Title   string  `json:"title" doc:"Game video title" minLength:"1" maxLength:"255"`
		Name    *string `json:"name,omitempty" doc:"Optional game video name" maxLength:"255"`
		Version int     `json:"version" doc:"Current entity version"`
	}
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listGameVideos",
		Method:      http.MethodGet,
		Path:        "/api/game-videos",
		Summary:     "List game videos with optional filters and pagination",
		Tags:        []string{"Game Videos"},
		Errors:      []int{400, 401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "listGameVideoTitles",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/titles",
		Summary:     "List distinct game video titles",
		Tags:        []string{"Game Videos"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.titles)
	huma.Register(api, huma.Operation{
		OperationID: "listGameVideoNames",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/names",
		Summary:     "List distinct game video names, optionally filtered by title",
		Tags:        []string{"Game Videos"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.names)
	huma.Register(api, huma.Operation{
		OperationID: "getMaxGameVideoFileCreatedAt",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/max-file-created-at",
		Summary:     "Get the maximum game video file creation time",
		Tags:        []string{"Game Videos"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.maxFileCreatedAt)
	huma.Register(api, huma.Operation{
		OperationID: "getGameVideoMap",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/map",
		Summary:     "Get a map of game video IDs to titles",
		Tags:        []string{"Game Videos"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.gameVideoMap)
	huma.Register(api, huma.Operation{
		OperationID: "getGameVideoTargetMap",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/target-map",
		Summary:     "Get a map of game video IDs to target labels",
		Tags:        []string{"Game Videos"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.targetMap)
	huma.Register(api, huma.Operation{
		OperationID: "getGameVideo",
		Method:      http.MethodGet,
		Path:        "/api/game-videos/{id}",
		Summary:     "Get a game video by ID",
		Tags:        []string{"Game Videos"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID: "createGameVideo", Method: http.MethodPost, Path: "/api/game-videos",
		Summary: "Create a game video", Tags: []string{"Game Videos"}, DefaultStatus: http.StatusCreated,
		Errors: []int{400, 401, 500, 503}, Security: security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateGameVideo", Method: http.MethodPut, Path: "/api/game-videos/{id}",
		Summary: "Update a game video", Tags: []string{"Game Videos"},
		Errors: []int{400, 401, 404, 409, 500, 503}, Security: security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID: "deleteGameVideo", Method: http.MethodDelete, Path: "/api/game-videos/{id}",
		Summary: "Delete a game video", Tags: []string{"Game Videos"}, DefaultStatus: http.StatusNoContent,
		Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, request *ListInput) (*ListOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	var title, name *string
	if request.Title.IsSet {
		title = &request.Title.Value
	}
	if request.Name.IsSet {
		name = &request.Name.Value
	}
	page, err := h.service.List(ctx, request.Page, request.Size, title, name)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &ListOutput{Body: page}, nil
}

func (h *Handler) titles(ctx context.Context, _ *struct{}) (*TitlesOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	titles, err := h.service.Titles(ctx)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &TitlesOutput{Body: titles}, nil
}

func (h *Handler) names(ctx context.Context, request *NamesInput) (*NamesOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	var title *string
	if request.Title.IsSet {
		title = &request.Title.Value
	}
	names, err := h.service.Names(ctx, title)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &NamesOutput{Body: names}, nil
}

func (h *Handler) maxFileCreatedAt(ctx context.Context, _ *struct{}) (*MaxFileCreatedAtOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	value, err := h.service.MaxFileCreatedAt(ctx)
	if err != nil {
		return nil, gameVideoError(err)
	}
	output := &MaxFileCreatedAtOutput{}
	output.Body.FileCreatedAt = value
	return output, nil
}

func (h *Handler) gameVideoMap(ctx context.Context, _ *struct{}) (*MapOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	result, err := h.service.Map(ctx)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &MapOutput{Body: result}, nil
}

func (h *Handler) targetMap(ctx context.Context, _ *struct{}) (*MapOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	result, err := h.service.TargetMap(ctx)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &MapOutput{Body: result}, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*GetOutput, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	item, err := h.service.Get(ctx, request.ID)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &GetOutput{Body: item}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*GetOutput, error) {
	principal, err := authenticatedPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	item, err := h.service.Create(ctx, request.Body.Title, request.Body.Name, request.Body.FileName, request.Body.FileCreatedAt, principal.ID)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &GetOutput{Body: item}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*GetOutput, error) {
	principal, err := authenticatedPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	item, err := h.service.Update(ctx, request.ID, request.Body.Title, request.Body.Name, request.Body.Version, principal.ID)
	if err != nil {
		return nil, gameVideoError(err)
	}
	return &GetOutput{Body: item}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	if _, err := authenticatedPrincipal(ctx); err != nil {
		return nil, err
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("game video service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID); err != nil {
		return nil, gameVideoError(err)
	}
	return nil, nil
}

func authenticatedPrincipal(ctx context.Context) (auth.Principal, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return auth.Principal{}, huma.Error401Unauthorized("valid access token required")
	}
	return principal, nil
}

func gameVideoError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidGameVideoRequest):
		return huma.Error400BadRequest("invalid game video request")
	case errors.Is(err, ErrGameVideoNotFound):
		return huma.Error404NotFound("game video not found")
	case errors.Is(err, ErrGameVideoVersionConflict):
		return huma.Error409Conflict("game video has been updated; reload and retry")
	default:
		slog.Error("read game video", "err", err)
		return huma.Error500InternalServerError("could not read game video")
	}
}
