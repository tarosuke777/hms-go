package trainings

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
	Body []TrainingResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Training ID"`
}

type CreateInput struct {
	Body struct {
		TrainingDate   string `json:"trainingDate" doc:"Date in YYYY-MM-DD format"`
		TrainingMenuID *int   `json:"trainingMenuId,omitempty" doc:"Training menu ID"`
		Weight         *int   `json:"weight,omitempty" doc:"Training weight"`
		Reps           *int   `json:"reps,omitempty" doc:"Repetition count"`
		Sets           *int   `json:"sets,omitempty" doc:"Set count"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Training ID"`
	Body struct {
		TrainingDate   string `json:"trainingDate" doc:"Date in YYYY-MM-DD format"`
		TrainingMenuID *int   `json:"trainingMenuId,omitempty" doc:"Training menu ID"`
		Weight         *int   `json:"weight,omitempty" doc:"Training weight"`
		Reps           *int   `json:"reps,omitempty" doc:"Repetition count"`
		Sets           *int   `json:"sets,omitempty" doc:"Set count"`
		Version        int    `json:"version" doc:"Current entity version"`
	}
}

type TrainingResponse struct {
	TrainingID     int       `json:"trainingId" doc:"Training ID"`
	TrainingDate   string    `json:"trainingDate" doc:"Training date (YYYY-MM-DD)"`
	TrainingMenuID *int      `json:"trainingMenuId" doc:"Training menu ID"`
	TrainingAreaID *int      `json:"trainingAreaId" doc:"Target area code derived from the training menu"`
	Weight         *int      `json:"weight" doc:"Training weight"`
	Reps           *int      `json:"reps" doc:"Repetition count"`
	Sets           *int      `json:"sets" doc:"Set count"`
	CreatedAt      time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt      time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy      int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy      int       `json:"updatedBy" doc:"Last updating user ID"`
	Version        int       `json:"version" doc:"Optimistic locking version"`
}

type TrainingOutput struct {
	Body TrainingResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listTrainings",
		Method:      http.MethodGet,
		Path:        "/api/trainings",
		Summary:     "List the authenticated user's trainings",
		Tags:        []string{"Trainings"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getTraining",
		Method:      http.MethodGet,
		Path:        "/api/trainings/{id}",
		Summary:     "Get a training owned by the authenticated user",
		Tags:        []string{"Trainings"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createTraining",
		Method:        http.MethodPost,
		Path:          "/api/trainings",
		Summary:       "Record a training for the authenticated user",
		Tags:          []string{"Trainings"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateTraining",
		Method:      http.MethodPut,
		Path:        "/api/trainings/{id}",
		Summary:     "Update a training owned by the authenticated user",
		Tags:        []string{"Trainings"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteTraining",
		Method:        http.MethodDelete,
		Path:          "/api/trainings/{id}",
		Summary:       "Delete a training owned by the authenticated user",
		Tags:          []string{"Trainings"},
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
		return nil, huma.Error503ServiceUnavailable("training service is not configured")
	}
	trainings, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, trainingError(err)
	}
	output := &ListOutput{Body: make([]TrainingResponse, 0, len(trainings))}
	for _, training := range trainings {
		output.Body = append(output.Body, toResponse(training))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*TrainingOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training service is not configured")
	}
	training, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, trainingError(err)
	}
	return &TrainingOutput{Body: toResponse(training)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*TrainingOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training service is not configured")
	}
	date, err := parseDate(request.Body.TrainingDate)
	if err != nil {
		return nil, trainingError(err)
	}
	training, err := h.service.Create(ctx, Training{
		TrainingDate:   date,
		TrainingMenuID: request.Body.TrainingMenuID,
		Weight:         request.Body.Weight,
		Reps:           request.Body.Reps,
		Sets:           request.Body.Sets,
	}, principal.ID)
	if err != nil {
		return nil, trainingError(err)
	}
	return &TrainingOutput{Body: toResponse(training)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*TrainingOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training service is not configured")
	}
	date, err := parseDate(request.Body.TrainingDate)
	if err != nil {
		return nil, trainingError(err)
	}
	training, err := h.service.Update(ctx, Training{
		ID:             request.ID,
		TrainingDate:   date,
		TrainingMenuID: request.Body.TrainingMenuID,
		Weight:         request.Body.Weight,
		Reps:           request.Body.Reps,
		Sets:           request.Body.Sets,
	}, request.Body.Version, principal.ID)
	if err != nil {
		return nil, trainingError(err)
	}
	return &TrainingOutput{Body: toResponse(training)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("training service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, trainingError(err)
	}
	return nil, nil
}

func trainingError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidTraining):
		return huma.Error400BadRequest("invalid training data")
	case errors.Is(err, ErrTrainingNotFound):
		return huma.Error404NotFound("training not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("training has been updated; reload and retry")
	default:
		slog.Error("manage training", "err", err)
		return huma.Error500InternalServerError("could not manage training")
	}
}

func toResponse(training Training) TrainingResponse {
	return TrainingResponse{
		TrainingID:     training.ID,
		TrainingDate:   training.TrainingDate.Format("2006-01-02"),
		TrainingMenuID: training.TrainingMenuID,
		TrainingAreaID: training.TrainingAreaID,
		Weight:         training.Weight,
		Reps:           training.Reps,
		Sets:           training.Sets,
		CreatedAt:      training.CreatedAt,
		UpdatedAt:      training.UpdatedAt,
		CreatedBy:      training.CreatedBy,
		UpdatedBy:      training.UpdatedBy,
		Version:        training.Version,
	}
}
