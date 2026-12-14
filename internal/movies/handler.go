package movies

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
	CastID  shared.OptionalParam[int]  `query:"castId" doc:"Filter by associated cast ID"`
	Genre   shared.OptionalParam[int]  `query:"genre" doc:"Movie genre code: 1=REAL, 2=ANIME, 99=OTHER"`
	IsAdult shared.OptionalParam[bool] `query:"isAdult" doc:"Filter by adult-content flag"`
}
type ListOutput struct{ Body []MovieResponse }
type GetInput struct {
	ID int `path:"id" doc:"Movie ID"`
}
type CreateInput struct {
	Body struct {
		Name    string  `json:"name" doc:"Movie name" minLength:"1" maxLength:"50"`
		CastID  *int    `json:"castId,omitempty" doc:"Associated cast ID"`
		Link    *string `json:"link,omitempty" doc:"Movie link" maxLength:"255"`
		Note    *string `json:"note,omitempty" doc:"Movie note"`
		Genre   int     `json:"genre" doc:"Movie genre code: 1=REAL, 2=ANIME, 99=OTHER"`
		IsAdult bool    `json:"isAdult,omitempty" doc:"Whether the movie is for adults"`
	}
}
type UpdateInput struct {
	ID   int `path:"id" doc:"Movie ID"`
	Body struct {
		Name    string  `json:"name" doc:"Movie name" minLength:"1" maxLength:"50"`
		CastID  *int    `json:"castId,omitempty" doc:"Associated cast ID"`
		Link    *string `json:"link,omitempty" doc:"Movie link" maxLength:"255"`
		Note    *string `json:"note,omitempty" doc:"Movie note"`
		Genre   int     `json:"genre" doc:"Movie genre code: 1=REAL, 2=ANIME, 99=OTHER"`
		IsAdult bool    `json:"isAdult,omitempty" doc:"Whether the movie is for adults"`
		Version int     `json:"version" doc:"Current entity version"`
	}
}
type MovieResponse struct {
	ID        int       `json:"id" doc:"Movie ID"`
	Name      string    `json:"name" doc:"Movie name"`
	CastID    *int      `json:"castId" doc:"Associated cast ID"`
	Link      *string   `json:"link" doc:"Movie link"`
	Note      *string   `json:"note" doc:"Movie note"`
	Genre     int       `json:"genre" doc:"Movie genre code"`
	IsAdult   bool      `json:"isAdult" doc:"Whether the movie is for adults"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}
type MovieOutput struct{ Body MovieResponse }

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listMovies", Method: http.MethodGet, Path: "/api/movies",
		Summary: "List the authenticated user's movies with optional filters",
		Tags:    []string{"Movies"}, Errors: []int{400, 401, 500, 503}, Security: security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getMovie", Method: http.MethodGet, Path: "/api/movies/{id}",
		Summary: "Get a movie owned by the authenticated user",
		Tags:    []string{"Movies"}, Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID: "createMovie", Method: http.MethodPost, Path: "/api/movies",
		Summary: "Register a movie for the authenticated user",
		Tags:    []string{"Movies"}, DefaultStatus: http.StatusCreated,
		Errors: []int{400, 401, 500, 503}, Security: security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateMovie", Method: http.MethodPut, Path: "/api/movies/{id}",
		Summary: "Update a movie owned by the authenticated user",
		Tags:    []string{"Movies"}, Errors: []int{400, 401, 404, 409, 500, 503}, Security: security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID: "deleteMovie", Method: http.MethodDelete, Path: "/api/movies/{id}",
		Summary: "Delete a movie owned by the authenticated user",
		Tags:    []string{"Movies"}, DefaultStatus: http.StatusNoContent,
		Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, request *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("movie service is not configured")
	}
	var castID, genreCode *int
	var isAdult *bool
	if request.CastID.IsSet {
		castID = &request.CastID.Value
	}
	if request.Genre.IsSet {
		genreCode = &request.Genre.Value
	}
	if request.IsAdult.IsSet {
		isAdult = &request.IsAdult.Value
	}
	items, err := h.service.List(ctx, principal.ID, castID, genreCode, isAdult)
	if err != nil {
		return nil, movieError(err)
	}
	output := &ListOutput{Body: make([]MovieResponse, 0, len(items))}
	for _, item := range items {
		output.Body = append(output.Body, toResponse(item))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*MovieOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("movie service is not configured")
	}
	item, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, movieError(err)
	}
	return &MovieOutput{Body: toResponse(item)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*MovieOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("movie service is not configured")
	}
	body := request.Body
	item, err := h.service.Create(ctx, body.Name, body.CastID, body.Link, body.Note, body.Genre, body.IsAdult, principal.ID)
	if err != nil {
		return nil, movieError(err)
	}
	return &MovieOutput{Body: toResponse(item)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*MovieOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("movie service is not configured")
	}
	body := request.Body
	item, err := h.service.Update(
		ctx, request.ID, body.Name, body.CastID, body.Link, body.Note,
		body.Genre, body.IsAdult, body.Version, principal.ID,
	)
	if err != nil {
		return nil, movieError(err)
	}
	return &MovieOutput{Body: toResponse(item)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("movie service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, movieError(err)
	}
	return nil, nil
}

func movieError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidMovie):
		return huma.Error400BadRequest("invalid movie data")
	case errors.Is(err, ErrCastNotFound):
		return huma.Error400BadRequest("cast not found or not owned by the authenticated user")
	case errors.Is(err, ErrMovieNotFound):
		return huma.Error404NotFound("movie not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("movie has been updated; reload and retry")
	default:
		slog.Error("manage movie", "err", err)
		return huma.Error500InternalServerError("could not manage movie")
	}
}

func toResponse(item Movie) MovieResponse {
	return MovieResponse{
		ID: item.ID, Name: item.Name, CastID: item.CastID, Link: item.Link, Note: item.Note,
		Genre: int(item.Genre), IsAdult: item.IsAdult, CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt, CreatedBy: item.CreatedBy, UpdatedBy: item.UpdatedBy,
		Version: item.Version,
	}
}
