package gamevideos

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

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
type MapOutput struct{ Body map[int64]string }
type GetInput struct {
	ID int64 `path:"id" doc:"Game video ID"`
}
type GetOutput struct{ Body Form }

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
	default:
		slog.Error("read game video", "err", err)
		return huma.Error500InternalServerError("could not read game video")
	}
}
