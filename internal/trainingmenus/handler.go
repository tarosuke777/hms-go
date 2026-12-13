package trainingmenus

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
	Body []TrainingMenuResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Training menu ID"`
}

type TargetAreaListOutput struct {
	Body []TargetArea
}

type CreateInput struct {
	Body struct {
		Name         string  `json:"name" doc:"Training menu name" minLength:"1" maxLength:"50"`
		TargetAreaID *int    `json:"targetAreaId,omitempty" doc:"Target area code from GET /api/target-areas"`
		Link         *string `json:"link,omitempty" doc:"Training reference link" maxLength:"255"`
		MaxWeight    *int    `json:"maxWeight,omitempty" doc:"Maximum weight"`
		MaxReps      *int    `json:"maxReps,omitempty" doc:"Maximum reps"`
		MaxSets      *int    `json:"maxSets,omitempty" doc:"Maximum sets"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Training menu ID"`
	Body struct {
		Name         string  `json:"name" doc:"Training menu name" minLength:"1" maxLength:"50"`
		TargetAreaID *int    `json:"targetAreaId,omitempty" doc:"Target area code from GET /api/target-areas"`
		Link         *string `json:"link,omitempty" doc:"Training reference link" maxLength:"255"`
		MaxWeight    *int    `json:"maxWeight,omitempty" doc:"Maximum weight"`
		MaxReps      *int    `json:"maxReps,omitempty" doc:"Maximum reps"`
		MaxSets      *int    `json:"maxSets,omitempty" doc:"Maximum sets"`
		Version      int     `json:"version" doc:"Current entity version"`
	}
}

type TrainingMenuResponse struct {
	ID           int       `json:"id" doc:"Training menu ID"`
	Name         string    `json:"name" doc:"Training menu name"`
	TargetAreaID *int      `json:"targetAreaId" doc:"Target area code"`
	Link         *string   `json:"link" doc:"Training reference link"`
	MaxWeight    *int      `json:"maxWeight" doc:"Maximum weight"`
	MaxReps      *int      `json:"maxReps" doc:"Maximum reps"`
	MaxSets      *int      `json:"maxSets" doc:"Maximum sets"`
	CreatedAt    time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt    time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy    int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy    int       `json:"updatedBy" doc:"Last updating user ID"`
	Version      int       `json:"version" doc:"Optimistic locking version"`
}

type TrainingMenuOutput struct {
	Body TrainingMenuResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listTargetAreas",
		Method:      http.MethodGet,
		Path:        "/api/target-areas",
		Summary:     "List target area codes and labels",
		Tags:        []string{"Training"},
		Errors:      []int{401},
		Security:    security,
	}, handler.listTargetAreas)
	huma.Register(api, huma.Operation{
		OperationID: "listTrainingMenus",
		Method:      http.MethodGet,
		Path:        "/api/training-menus",
		Summary:     "List the authenticated user's training menus",
		Tags:        []string{"Training Menus"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getTrainingMenu",
		Method:      http.MethodGet,
		Path:        "/api/training-menus/{id}",
		Summary:     "Get a training menu owned by the authenticated user",
		Tags:        []string{"Training Menus"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createTrainingMenu",
		Method:        http.MethodPost,
		Path:          "/api/training-menus",
		Summary:       "Create a training menu for the authenticated user",
		Tags:          []string{"Training Menus"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateTrainingMenu",
		Method:      http.MethodPut,
		Path:        "/api/training-menus/{id}",
		Summary:     "Update a training menu owned by the authenticated user",
		Tags:        []string{"Training Menus"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteTrainingMenu",
		Method:        http.MethodDelete,
		Path:          "/api/training-menus/{id}",
		Summary:       "Delete a training menu owned by the authenticated user",
		Tags:          []string{"Training Menus"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{400, 401, 404, 500, 503},
		Security:      security,
	}, handler.delete)
}

func (h *Handler) listTargetAreas(ctx context.Context, _ *struct{}) (*TargetAreaListOutput, error) {
	if _, ok := auth.PrincipalFromContext(ctx); !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	return &TargetAreaListOutput{Body: TargetAreas()}, nil
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training menu service is not configured")
	}
	menus, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, trainingMenuError(err)
	}
	output := &ListOutput{Body: make([]TrainingMenuResponse, 0, len(menus))}
	for _, menu := range menus {
		output.Body = append(output.Body, toResponse(menu))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*TrainingMenuOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training menu service is not configured")
	}
	menu, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, trainingMenuError(err)
	}
	return &TrainingMenuOutput{Body: toResponse(menu)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*TrainingMenuOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training menu service is not configured")
	}
	body := request.Body
	menu, err := h.service.Create(ctx, TrainingMenu{
		Name:         body.Name,
		TargetAreaID: body.TargetAreaID,
		Link:         body.Link,
		MaxWeight:    body.MaxWeight,
		MaxReps:      body.MaxReps,
		MaxSets:      body.MaxSets,
	}, principal.ID)
	if err != nil {
		return nil, trainingMenuError(err)
	}
	return &TrainingMenuOutput{Body: toResponse(menu)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*TrainingMenuOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training menu service is not configured")
	}
	body := request.Body
	menu, err := h.service.Update(ctx, TrainingMenu{
		ID:           request.ID,
		Name:         body.Name,
		TargetAreaID: body.TargetAreaID,
		Link:         body.Link,
		MaxWeight:    body.MaxWeight,
		MaxReps:      body.MaxReps,
		MaxSets:      body.MaxSets,
	}, body.Version, principal.ID)
	if err != nil {
		return nil, trainingMenuError(err)
	}
	return &TrainingMenuOutput{Body: toResponse(menu)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training menu service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, trainingMenuError(err)
	}
	return nil, nil
}

func trainingMenuError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidMenu):
		return huma.Error400BadRequest("invalid training menu data")
	case errors.Is(err, ErrMenuNotFound):
		return huma.Error404NotFound("training menu not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("training menu has been updated; reload and retry")
	default:
		slog.Error("manage training menu", "err", err)
		return huma.Error500InternalServerError("could not manage training menu")
	}
}

func toResponse(menu TrainingMenu) TrainingMenuResponse {
	return TrainingMenuResponse{
		ID:           menu.ID,
		Name:         menu.Name,
		TargetAreaID: menu.TargetAreaID,
		Link:         menu.Link,
		MaxWeight:    menu.MaxWeight,
		MaxReps:      menu.MaxReps,
		MaxSets:      menu.MaxSets,
		CreatedAt:    menu.CreatedAt,
		UpdatedAt:    menu.UpdatedAt,
		CreatedBy:    menu.CreatedBy,
		UpdatedBy:    menu.UpdatedBy,
		Version:      menu.Version,
	}
}
