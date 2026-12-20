package bookreadinglogs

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
	BookID shared.OptionalParam[int] `query:"bookId" doc:"Filter by book ID"`
}

type ListOutput struct {
	Body []ReadingLogResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Book reading log ID"`
}

type CreateInput struct {
	Body struct {
		BookID   int     `json:"bookId" doc:"Owned book ID"`
		ReadDate string  `json:"readDate" doc:"Date in YYYY-MM-DD format"`
		Memo     *string `json:"memo,omitempty" doc:"Reading memo"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Book reading log ID"`
	Body struct {
		BookID   int     `json:"bookId" doc:"Owned book ID"`
		ReadDate string  `json:"readDate" doc:"Date in YYYY-MM-DD format"`
		Memo     *string `json:"memo,omitempty" doc:"Reading memo"`
		Version  int     `json:"version" doc:"Current entity version"`
	}
}

type ReadingLogResponse struct {
	ID        int       `json:"id" doc:"Book reading log ID"`
	BookID    int       `json:"bookId" doc:"Book ID"`
	ReadDate  string    `json:"readDate" doc:"Reading date (YYYY-MM-DD)"`
	Memo      *string   `json:"memo" doc:"Reading memo"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type ReadingLogOutput struct {
	Body ReadingLogResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listBookReadingLogs", Method: http.MethodGet, Path: "/api/book-reading-logs",
		Summary: "List the authenticated user's book reading logs", Tags: []string{"Book Reading Logs"},
		Errors: []int{400, 401, 500, 503}, Security: security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getBookReadingLog", Method: http.MethodGet, Path: "/api/book-reading-logs/{id}",
		Summary: "Get a book reading log owned by the authenticated user", Tags: []string{"Book Reading Logs"},
		Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID: "createBookReadingLog", Method: http.MethodPost, Path: "/api/book-reading-logs",
		Summary: "Create a book reading log", Tags: []string{"Book Reading Logs"},
		DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateBookReadingLog", Method: http.MethodPut, Path: "/api/book-reading-logs/{id}",
		Summary: "Update a book reading log owned by the authenticated user", Tags: []string{"Book Reading Logs"},
		Errors: []int{400, 401, 404, 409, 500, 503}, Security: security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID: "deleteBookReadingLog", Method: http.MethodDelete, Path: "/api/book-reading-logs/{id}",
		Summary: "Delete a book reading log owned by the authenticated user", Tags: []string{"Book Reading Logs"},
		DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 404, 500, 503}, Security: security,
	}, handler.delete)
}

func (h *Handler) list(ctx context.Context, request *ListInput) (*ListOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book reading log service is not configured")
	}
	var bookID *int
	if request.BookID.IsSet {
		bookID = &request.BookID.Value
	}
	logs, err := h.service.List(ctx, principal.ID, bookID)
	if err != nil {
		return nil, readingLogError(err)
	}
	output := &ListOutput{Body: make([]ReadingLogResponse, 0, len(logs))}
	for _, log := range logs {
		output.Body = append(output.Body, toResponse(log))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*ReadingLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book reading log service is not configured")
	}
	log, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, readingLogError(err)
	}
	return &ReadingLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*ReadingLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book reading log service is not configured")
	}
	date, err := ParseDate(request.Body.ReadDate)
	if err != nil {
		return nil, readingLogError(err)
	}
	log, err := h.service.Create(ctx, ReadingLog{
		BookID: request.Body.BookID, ReadDate: date, Memo: request.Body.Memo,
	}, principal.ID)
	if err != nil {
		return nil, readingLogError(err)
	}
	return &ReadingLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*ReadingLogOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book reading log service is not configured")
	}
	date, err := ParseDate(request.Body.ReadDate)
	if err != nil {
		return nil, readingLogError(err)
	}
	log, err := h.service.Update(ctx, ReadingLog{
		ID: request.ID, BookID: request.Body.BookID, ReadDate: date, Memo: request.Body.Memo,
	}, request.Body.Version, principal.ID)
	if err != nil {
		return nil, readingLogError(err)
	}
	return &ReadingLogOutput{Body: toResponse(log)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book reading log service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, readingLogError(err)
	}
	return nil, nil
}

func readingLogError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidReadingLog):
		return huma.Error400BadRequest("invalid book reading log data")
	case errors.Is(err, ErrBookNotFound):
		return huma.Error404NotFound("owned book not found")
	case errors.Is(err, ErrReadingLogNotFound):
		return huma.Error404NotFound("book reading log not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("book reading log has been updated; reload and retry")
	default:
		slog.Error("manage book reading log", "err", err)
		return huma.Error500InternalServerError("could not manage book reading log")
	}
}

func toResponse(log ReadingLog) ReadingLogResponse {
	return ReadingLogResponse{
		ID: log.ID, BookID: log.BookID, ReadDate: log.ReadDate.Format("2006-01-02"),
		Memo: log.Memo, CreatedAt: log.CreatedAt, UpdatedAt: log.UpdatedAt,
		CreatedBy: log.CreatedBy, UpdatedBy: log.UpdatedBy, Version: log.Version,
	}
}
