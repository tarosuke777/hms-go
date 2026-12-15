package activitylogs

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
	Body []ActivityLogResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Activity log ID"`
}

type CreateInput struct {
	Body struct {
		ActivityDate string  `json:"activityDate" doc:"Activity date in YYYY-MM-DD format"`
		TargetType   string  `json:"targetType" doc:"Target type: BOOK, VIDEO, or GAME_VIDEO"`
		TargetID     int     `json:"targetId" doc:"Target ID"`
		Memo         *string `json:"memo,omitempty" doc:"Activity memo"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Activity log ID"`
	Body struct {
		ActivityDate string  `json:"activityDate" doc:"Activity date in YYYY-MM-DD format"`
		TargetType   string  `json:"targetType" doc:"Target type: BOOK, VIDEO, or GAME_VIDEO"`
		TargetID     int     `json:"targetId" doc:"Target ID"`
		Memo         *string `json:"memo,omitempty" doc:"Activity memo"`
		Version      int     `json:"version" doc:"Current entity version"`
	}
}

type ActivityLogResponse struct {
	ID           int       `json:"id" doc:"Activity log ID"`
	ActivityDate string    `json:"activityDate" doc:"Activity date (YYYY-MM-DD)"`
	TargetType   string    `json:"targetType" doc:"Normalized target type"`
	TargetLabel  string    `json:"targetLabel" doc:"Japanese target type label"`
	TargetID     int       `json:"targetId" doc:"Target ID"`
	Memo         *string   `json:"memo" doc:"Activity memo"`
	CreatedAt    time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt    time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy    int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy    int       `json:"updatedBy" doc:"Last updating user ID"`
	Version      int       `json:"version" doc:"Optimistic locking version"`
}

type ActivityLogOutput struct {
	Body ActivityLogResponse
}

type TargetTypesOutput struct {
	Body []TargetTypeInfo
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listActivityLogs",
		Method:      http.MethodGet,
		Path:        "/api/activity-logs",
		Summary:     "List the authenticated user's activity logs",
		Tags:        []string{"Activity Logs"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getActivityLog",
		Method:      http.MethodGet,
		Path:        "/api/activity-logs/{id}",
		Summary:     "Get an activity log owned by the authenticated user",
		Tags:        []string{"Activity Logs"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createActivityLog",
		Method:        http.MethodPost,
		Path:          "/api/activity-logs",
		Summary:       "Create an activity log for the authenticated user",
		Tags:          []string{"Activity Logs"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateActivityLog",
		Method:      http.MethodPut,
		Path:        "/api/activity-logs/{id}",
		Summary:     "Update an activity log owned by the authenticated user",
		Tags:        []string{"Activity Logs"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteActivityLog",
		Method:        http.MethodDelete,
		Path:          "/api/activity-logs/{id}",
		Summary:       "Delete an activity log owned by the authenticated user",
		Tags:          []string{"Activity Logs"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{400, 401, 404, 500, 503},
		Security:      security,
	}, handler.delete)
	huma.Register(api, huma.Operation{
		OperationID: "listActivityLogTargetTypes",
		Method:      http.MethodGet,
		Path:        "/api/activity-log-target-types",
		Summary:     "List activity log target types",
		Tags:        []string{"Activity Logs"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.listTargetTypes)
}

func (h *Handler) list(ctx context.Context, _ *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("activity log service is not configured")
	}
	logs, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, activityLogError(err)
	}
	output := &ListOutput{Body: make([]ActivityLogResponse, 0, len(logs))}
	for _, log := range logs {
		output.Body = append(output.Body, toResponse(log))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*ActivityLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("activity log service is not configured")
	}
	log, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, activityLogError(err)
	}
	return &ActivityLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*ActivityLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("activity log service is not configured")
	}
	date, err := ParseDate(request.Body.ActivityDate)
	if err != nil {
		return nil, activityLogError(err)
	}
	log, err := h.service.Create(ctx, ActivityLog{
		ActivityDate: date,
		TargetType:   NormalizeLegacyValue(request.Body.TargetType),
		TargetID:     request.Body.TargetID,
		Memo:         request.Body.Memo,
	}, principal.ID)
	if err != nil {
		return nil, activityLogError(err)
	}
	return &ActivityLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*ActivityLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("activity log service is not configured")
	}
	date, err := ParseDate(request.Body.ActivityDate)
	if err != nil {
		return nil, activityLogError(err)
	}
	log, err := h.service.Update(ctx, ActivityLog{
		ID:           request.ID,
		ActivityDate: date,
		TargetType:   NormalizeLegacyValue(request.Body.TargetType),
		TargetID:     request.Body.TargetID,
		Memo:         request.Body.Memo,
	}, request.Body.Version, principal.ID)
	if err != nil {
		return nil, activityLogError(err)
	}
	return &ActivityLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("activity log service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, activityLogError(err)
	}
	return nil, nil
}

func (h *Handler) listTargetTypes(context.Context, *struct{}) (*TargetTypesOutput, error) {
	return &TargetTypesOutput{Body: TargetTypes()}, nil
}

func activityLogError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidActivityLog):
		return huma.Error400BadRequest("invalid activity log data or target")
	case errors.Is(err, ErrActivityLogNotFound):
		return huma.Error404NotFound("activity log not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("activity log has been updated; reload and retry")
	default:
		slog.Error("manage activity log", "err", err)
		return huma.Error500InternalServerError("could not manage activity log")
	}
}

func toResponse(log ActivityLog) ActivityLogResponse {
	log.TargetType = NormalizeLegacyValue(log.TargetType)
	label := log.TargetType
	for _, targetType := range TargetTypes() {
		if targetType.Code == log.TargetType {
			label = targetType.Label
			break
		}
	}
	return ActivityLogResponse{
		ID:           log.ID,
		ActivityDate: log.ActivityDate.Format("2006-01-02"),
		TargetType:   log.TargetType,
		TargetLabel:  label,
		TargetID:     log.TargetID,
		Memo:         log.Memo,
		CreatedAt:    log.CreatedAt,
		UpdatedAt:    log.UpdatedAt,
		CreatedBy:    log.CreatedBy,
		UpdatedBy:    log.UpdatedBy,
		Version:      log.Version,
	}
}
