package users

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
	Body []UserResponse
}

type GetInput struct {
	ID int `path:"id" doc:"User ID"`
}

type CreateInput struct {
	Body struct {
		Name     string `json:"name" doc:"User name" minLength:"1" maxLength:"50"`
		Password string `json:"password" doc:"4-20 ASCII alphanumeric characters" format:"password" minLength:"4" maxLength:"20" pattern:"^[a-zA-Z0-9]+$"`
		Role     string `json:"role,omitempty" doc:"ADMIN or GENERAL; defaults to GENERAL" enum:"ADMIN,GENERAL"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"User ID"`
	Body struct {
		Name     string `json:"name" doc:"User name" minLength:"1" maxLength:"50"`
		Password string `json:"password,omitempty" doc:"Optional new password; omit to keep the current password" format:"password"`
		Role     string `json:"role" doc:"ADMIN or GENERAL" enum:"ADMIN,GENERAL"`
		Version  int    `json:"version" doc:"Current entity version"`
	}
}

type UserResponse struct {
	ID        int       `json:"id" doc:"User ID"`
	Name      string    `json:"name" doc:"User name"`
	Role      string    `json:"role" doc:"User role"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type UserOutput struct {
	Body UserResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listUsers",
		Method:      http.MethodGet,
		Path:        "/api/users",
		Summary:     "List users (administrators only)",
		Tags:        []string{"Users"},
		Errors:      []int{401, 403, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getUser",
		Method:      http.MethodGet,
		Path:        "/api/users/{id}",
		Summary:     "Get a user (administrators only)",
		Tags:        []string{"Users"},
		Errors:      []int{400, 401, 403, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createUser",
		Method:        http.MethodPost,
		Path:          "/api/users",
		Summary:       "Create a user (administrators only)",
		Tags:          []string{"Users"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 403, 409, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateUser",
		Method:      http.MethodPut,
		Path:        "/api/users/{id}",
		Summary:     "Update a user (administrators only)",
		Tags:        []string{"Users"},
		Errors:      []int{400, 401, 403, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	if _, ok := auth.PrincipalFromContext(ctx); !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("user service is not configured")
	}
	users, err := h.service.List(ctx)
	if err != nil {
		slog.Error("list users", "err", err)
		return nil, huma.Error500InternalServerError("could not list users")
	}
	output := &ListOutput{Body: make([]UserResponse, 0, len(users))}
	for _, user := range users {
		output.Body = append(output.Body, toResponse(user))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*UserOutput, error) {
	if _, ok := auth.PrincipalFromContext(ctx); !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("user service is not configured")
	}
	user, err := h.service.Get(ctx, request.ID)
	if err != nil {
		return nil, userError(err)
	}
	return &UserOutput{Body: toResponse(user)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*UserOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("user service is not configured")
	}
	user, err := h.service.Create(ctx, request.Body.Name, request.Body.Password, request.Body.Role, principal.ID)
	if err != nil {
		return nil, userError(err)
	}
	return &UserOutput{Body: toResponse(user)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*UserOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("user service is not configured")
	}
	user, err := h.service.Update(
		ctx,
		request.ID,
		request.Body.Name,
		request.Body.Password,
		request.Body.Role,
		request.Body.Version,
		principal.ID,
	)
	if err != nil {
		return nil, userError(err)
	}
	return &UserOutput{Body: toResponse(user)}, nil
}

func userError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidUser):
		return huma.Error400BadRequest("invalid user data")
	case errors.Is(err, ErrNameAlreadyExists):
		return huma.Error409Conflict("user name already exists")
	case errors.Is(err, ErrUserNotFound):
		return huma.Error404NotFound("user not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("user has been updated; reload and retry")
	default:
		slog.Error("manage user", "err", err)
		return huma.Error500InternalServerError("could not manage user")
	}
}

func toResponse(user User) UserResponse {
	return UserResponse{
		ID:        user.ID,
		Name:      user.Name,
		Role:      roleName(user.Role),
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
		CreatedBy: user.CreatedBy,
		UpdatedBy: user.UpdatedBy,
		Version:   user.Version,
	}
}
