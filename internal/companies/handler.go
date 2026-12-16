package companies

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
	Body []CompanyResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Company ID"`
}

type CreateInput struct {
	Body struct {
		Name                  string  `json:"name" doc:"Company name" minLength:"1" maxLength:"255"`
		Note                  *string `json:"note,omitempty" doc:"Company note"`
		JobApplicationHistory *string `json:"jobApplicationHistory,omitempty" doc:"Job application history"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Company ID"`
	Body struct {
		Name                  string  `json:"name" doc:"Company name" minLength:"1" maxLength:"255"`
		Note                  *string `json:"note,omitempty" doc:"Company note"`
		JobApplicationHistory *string `json:"jobApplicationHistory,omitempty" doc:"Job application history"`
		Version               int     `json:"version" doc:"Current entity version"`
	}
}

type CompanyResponse struct {
	ID                    int       `json:"id" doc:"Company ID"`
	Name                  string    `json:"name" doc:"Company name"`
	Note                  *string   `json:"note" doc:"Company note"`
	JobApplicationHistory *string   `json:"jobApplicationHistory" doc:"Job application history"`
	CreatedAt             time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt             time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy             int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy             int       `json:"updatedBy" doc:"Last updating user ID"`
	Version               int       `json:"version" doc:"Optimistic locking version"`
}

type CompanyOutput struct {
	Body CompanyResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listCompanies",
		Method:      http.MethodGet,
		Path:        "/api/companies",
		Summary:     "List the authenticated user's companies",
		Tags:        []string{"Companies"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getCompany",
		Method:      http.MethodGet,
		Path:        "/api/companies/{id}",
		Summary:     "Get a company owned by the authenticated user",
		Tags:        []string{"Companies"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createCompany",
		Method:        http.MethodPost,
		Path:          "/api/companies",
		Summary:       "Register a company for the authenticated user",
		Tags:          []string{"Companies"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateCompany",
		Method:      http.MethodPut,
		Path:        "/api/companies/{id}",
		Summary:     "Update a company owned by the authenticated user",
		Tags:        []string{"Companies"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteCompany",
		Method:        http.MethodDelete,
		Path:          "/api/companies/{id}",
		Summary:       "Delete a company owned by the authenticated user",
		Tags:          []string{"Companies"},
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
		return nil, huma.Error503ServiceUnavailable("company service is not configured")
	}
	companies, err := h.service.List(ctx, principal.ID)
	if err != nil {
		return nil, companyError(err)
	}
	output := &ListOutput{Body: make([]CompanyResponse, 0, len(companies))}
	for _, company := range companies {
		output.Body = append(output.Body, toResponse(company))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*CompanyOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("company service is not configured")
	}
	company, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, companyError(err)
	}
	return &CompanyOutput{Body: toResponse(company)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*CompanyOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("company service is not configured")
	}
	company, err := h.service.Create(ctx, request.Body.Name, request.Body.Note, request.Body.JobApplicationHistory, principal.ID)
	if err != nil {
		return nil, companyError(err)
	}
	return &CompanyOutput{Body: toResponse(company)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*CompanyOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("company service is not configured")
	}
	company, err := h.service.Update(
		ctx,
		request.ID,
		request.Body.Name,
		request.Body.Note,
		request.Body.JobApplicationHistory,
		request.Body.Version,
		principal.ID,
	)
	if err != nil {
		return nil, companyError(err)
	}
	return &CompanyOutput{Body: toResponse(company)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("company service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, companyError(err)
	}
	return nil, nil
}

func companyError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCompany):
		return huma.Error400BadRequest("invalid company data")
	case errors.Is(err, ErrCompanyNotFound):
		return huma.Error404NotFound("company not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("company has been updated; reload and retry")
	default:
		slog.Error("manage company", "err", err)
		return huma.Error500InternalServerError("could not manage company")
	}
}

func toResponse(company Company) CompanyResponse {
	return CompanyResponse{
		ID:                    company.ID,
		Name:                  company.Name,
		Note:                  company.Note,
		JobApplicationHistory: company.JobApplicationHistory,
		CreatedAt:             company.CreatedAt,
		UpdatedAt:             company.UpdatedAt,
		CreatedBy:             company.CreatedBy,
		UpdatedBy:             company.UpdatedBy,
		Version:               company.Version,
	}
}
