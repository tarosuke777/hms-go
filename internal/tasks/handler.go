package tasks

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
	Status   shared.OptionalParam[int] `query:"status" doc:"Status code: 1=TODO, 2=COMPLETED, 3=CANCELLED"`
	Category shared.OptionalParam[int] `query:"category" doc:"Category code: 1=IMMEDIATE, 2=BACKLOG"`
}

type ListOutput struct {
	Body []TaskResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Task ID"`
}

type CreateInput struct {
	Body struct {
		Name       *string `json:"name,omitempty" doc:"Task name" maxLength:"50"`
		Note       *string `json:"note,omitempty" doc:"Task note"`
		Status     int     `json:"status" doc:"Status code: 1=TODO, 2=COMPLETED, 3=CANCELLED"`
		Category   int     `json:"category" doc:"Category code: 1=IMMEDIATE, 2=BACKLOG"`
		Importance *int    `json:"importance,omitempty" doc:"Priority code: 1=HIGH, 2=LOW"`
		Urgency    *int    `json:"urgency,omitempty" doc:"Priority code: 1=HIGH, 2=LOW"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Task ID"`
	Body struct {
		Name       *string `json:"name,omitempty" doc:"Task name" maxLength:"50"`
		Note       *string `json:"note,omitempty" doc:"Task note"`
		Status     int     `json:"status" doc:"Status code: 1=TODO, 2=COMPLETED, 3=CANCELLED"`
		Category   int     `json:"category" doc:"Category code: 1=IMMEDIATE, 2=BACKLOG"`
		Importance *int    `json:"importance,omitempty" doc:"Priority code: 1=HIGH, 2=LOW"`
		Urgency    *int    `json:"urgency,omitempty" doc:"Priority code: 1=HIGH, 2=LOW"`
		Version    int     `json:"version" doc:"Current entity version"`
	}
}

type TaskResponse struct {
	ID         int       `json:"id" doc:"Task ID"`
	Name       *string   `json:"name" doc:"Task name"`
	Note       *string   `json:"note" doc:"Task note"`
	Status     int       `json:"status" doc:"Status code"`
	Category   int       `json:"category" doc:"Category code"`
	Importance *int      `json:"importance" doc:"Priority code"`
	Urgency    *int      `json:"urgency" doc:"Priority code"`
	CreatedAt  time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt  time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy  int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy  int       `json:"updatedBy" doc:"Last updating user ID"`
	Version    int       `json:"version" doc:"Optimistic locking version"`
}

type TaskOutput struct {
	Body TaskResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listTasks",
		Method:      http.MethodGet,
		Path:        "/api/tasks",
		Summary:     "List the authenticated user's tasks",
		Tags:        []string{"Tasks"},
		Errors:      []int{400, 401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getTask",
		Method:      http.MethodGet,
		Path:        "/api/tasks/{id}",
		Summary:     "Get a task owned by the authenticated user",
		Tags:        []string{"Tasks"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createTask",
		Method:        http.MethodPost,
		Path:          "/api/tasks",
		Summary:       "Create a task for the authenticated user",
		Tags:          []string{"Tasks"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateTask",
		Method:      http.MethodPut,
		Path:        "/api/tasks/{id}",
		Summary:     "Update a task owned by the authenticated user",
		Tags:        []string{"Tasks"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteTask",
		Method:        http.MethodDelete,
		Path:          "/api/tasks/{id}",
		Summary:       "Delete a task owned by the authenticated user",
		Tags:          []string{"Tasks"},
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
		return nil, huma.Error503ServiceUnavailable("task service is not configured")
	}
	var statusCode, categoryCode *int
	if request.Status.IsSet {
		statusCode = &request.Status.Value
	}
	if request.Category.IsSet {
		categoryCode = &request.Category.Value
	}
	tasks, err := h.service.List(ctx, principal.ID, statusCode, categoryCode)
	if err != nil {
		return nil, taskError(err)
	}
	output := &ListOutput{Body: make([]TaskResponse, 0, len(tasks))}
	for _, task := range tasks {
		output.Body = append(output.Body, toResponse(task))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*TaskOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("task service is not configured")
	}
	task, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, taskError(err)
	}
	return &TaskOutput{Body: toResponse(task)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*TaskOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("task service is not configured")
	}
	input := request.Body
	task, err := h.service.Create(ctx, Task{
		Name:       input.Name,
		Note:       input.Note,
		Status:     Status(input.Status),
		Category:   Category(input.Category),
		Importance: priorityPointer(input.Importance),
		Urgency:    priorityPointer(input.Urgency),
	}, principal.ID)
	if err != nil {
		return nil, taskError(err)
	}
	return &TaskOutput{Body: toResponse(task)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*TaskOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("task service is not configured")
	}
	input := request.Body
	task, err := h.service.Update(ctx, Task{
		ID:         request.ID,
		Name:       input.Name,
		Note:       input.Note,
		Status:     Status(input.Status),
		Category:   Category(input.Category),
		Importance: priorityPointer(input.Importance),
		Urgency:    priorityPointer(input.Urgency),
	}, input.Version, principal.ID)
	if err != nil {
		return nil, taskError(err)
	}
	return &TaskOutput{Body: toResponse(task)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("task service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, taskError(err)
	}
	return nil, nil
}

func taskError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidTask):
		return huma.Error400BadRequest("invalid task data")
	case errors.Is(err, ErrTaskNotFound):
		return huma.Error404NotFound("task not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("task has been updated; reload and retry")
	default:
		slog.Error("manage task", "err", err)
		return huma.Error500InternalServerError("could not manage task")
	}
}

func toResponse(task Task) TaskResponse {
	return TaskResponse{
		ID:         task.ID,
		Name:       task.Name,
		Note:       task.Note,
		Status:     int(task.Status),
		Category:   int(task.Category),
		Importance: priorityCode(task.Importance),
		Urgency:    priorityCode(task.Urgency),
		CreatedAt:  task.CreatedAt,
		UpdatedAt:  task.UpdatedAt,
		CreatedBy:  task.CreatedBy,
		UpdatedBy:  task.UpdatedBy,
		Version:    task.Version,
	}
}

func priorityPointer(value *int) *PriorityLevel {
	if value == nil {
		return nil
	}
	priority := PriorityLevel(*value)
	return &priority
}

func priorityCode(value *PriorityLevel) *int {
	if value == nil {
		return nil
	}
	code := int(*value)
	return &code
}
