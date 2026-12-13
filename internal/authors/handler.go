package authors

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
	Body []AuthorResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Author ID"`
}

type CreateInput struct {
	Body struct {
		Name string `json:"name" doc:"Author name" minLength:"1" maxLength:"50"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Author ID"`
	Body struct {
		Name    string `json:"name" doc:"Author name" minLength:"1" maxLength:"50"`
		Version int    `json:"version" doc:"Current entity version"`
	}
}

type AuthorResponse struct {
	ID        int       `json:"id" doc:"Author ID"`
	Name      string    `json:"name" doc:"Author name"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type AuthorOutput struct {
	Body AuthorResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listAuthors",
		Method:      http.MethodGet,
		Path:        "/api/authors",
		Summary:     "List the authenticated user's authors",
		Tags:        []string{"Authors"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getAuthor",
		Method:      http.MethodGet,
		Path:        "/api/authors/{id}",
		Summary:     "Get an author owned by the authenticated user",
		Tags:        []string{"Authors"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createAuthor",
		Method:        http.MethodPost,
		Path:          "/api/authors",
		Summary:       "Register an author for the authenticated user",
		Tags:          []string{"Authors"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateAuthor",
		Method:      http.MethodPut,
		Path:        "/api/authors/{id}",
		Summary:     "Update an author owned by the authenticated user",
		Tags:        []string{"Authors"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteAuthor",
		Method:        http.MethodDelete,
		Path:          "/api/authors/{id}",
		Summary:       "Delete an author owned by the authenticated user",
		Tags:          []string{"Authors"},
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
		return nil, huma.Error503ServiceUnavailable("author service is not configured")
	}
	authors, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, authorError(err)
	}
	output := &ListOutput{Body: make([]AuthorResponse, 0, len(authors))}
	for _, author := range authors {
		output.Body = append(output.Body, toResponse(author))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*AuthorOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("author service is not configured")
	}
	author, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, authorError(err)
	}
	return &AuthorOutput{Body: toResponse(author)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*AuthorOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("author service is not configured")
	}
	author, err := h.service.Create(ctx, request.Body.Name, principal.ID)
	if err != nil {
		return nil, authorError(err)
	}
	return &AuthorOutput{Body: toResponse(author)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*AuthorOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("author service is not configured")
	}
	author, err := h.service.Update(ctx, request.ID, request.Body.Name, request.Body.Version, principal.ID)
	if err != nil {
		return nil, authorError(err)
	}
	return &AuthorOutput{Body: toResponse(author)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("author service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, authorError(err)
	}
	return nil, nil
}

func authorError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidAuthor):
		return huma.Error400BadRequest("invalid author data")
	case errors.Is(err, ErrAuthorNotFound):
		return huma.Error404NotFound("author not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("author has been updated; reload and retry")
	default:
		slog.Error("manage author", "err", err)
		return huma.Error500InternalServerError("could not manage author")
	}
}

func toResponse(author Author) AuthorResponse {
	return AuthorResponse{
		ID:        author.ID,
		Name:      author.Name,
		CreatedAt: author.CreatedAt,
		UpdatedAt: author.UpdatedAt,
		CreatedBy: author.CreatedBy,
		UpdatedBy: author.UpdatedBy,
		Version:   author.Version,
	}
}
