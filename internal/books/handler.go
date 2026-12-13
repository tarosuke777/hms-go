package books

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
	Genre    shared.OptionalParam[int]  `query:"genre" doc:"Book genre code: 1=TECHNICAL, 2=MANGA, 3=NOVEL, 4=PHOTO_BOOK, 99=OTHER"`
	AuthorID shared.OptionalParam[int]  `query:"authorId" doc:"Filter by author ID"`
	IsAdult  shared.OptionalParam[bool] `query:"isAdult" doc:"Filter by adult-content flag"`
}

type ListOutput struct {
	Body []BookResponse
}

type GetInput struct {
	ID int `path:"id" doc:"Book ID"`
}

type CreateInput struct {
	Body struct {
		Name     string  `json:"name" doc:"Book name" minLength:"1" maxLength:"50"`
		AuthorID int     `json:"authorId" doc:"Author ID"`
		Link     *string `json:"link,omitempty" doc:"Book URL" maxLength:"255"`
		Note     *string `json:"note,omitempty" doc:"Book note"`
		Genre    int     `json:"genre" doc:"Genre code: 1=TECHNICAL, 2=MANGA, 3=NOVEL, 4=PHOTO_BOOK, 99=OTHER"`
		IsAdult  bool    `json:"isAdult,omitempty" doc:"Whether the book is for adults"`
	}
}

type UpdateInput struct {
	ID   int `path:"id" doc:"Book ID"`
	Body struct {
		Name     string  `json:"name" doc:"Book name" minLength:"1" maxLength:"50"`
		AuthorID int     `json:"authorId" doc:"Author ID"`
		Link     *string `json:"link,omitempty" doc:"Book URL" maxLength:"255"`
		Note     *string `json:"note,omitempty" doc:"Book note"`
		Genre    int     `json:"genre" doc:"Genre code: 1=TECHNICAL, 2=MANGA, 3=NOVEL, 4=PHOTO_BOOK, 99=OTHER"`
		IsAdult  bool    `json:"isAdult,omitempty" doc:"Whether the book is for adults"`
		Version  int     `json:"version" doc:"Current entity version"`
	}
}

type BookResponse struct {
	ID        int       `json:"id" doc:"Book ID"`
	Name      string    `json:"name" doc:"Book name"`
	AuthorID  *int      `json:"authorId" doc:"Author ID"`
	Link      *string   `json:"link" doc:"Book URL"`
	Note      *string   `json:"note" doc:"Book note"`
	Genre     int       `json:"genre" doc:"Book genre code"`
	IsAdult   bool      `json:"isAdult" doc:"Whether the book is for adults"`
	CreatedAt time.Time `json:"createdAt" doc:"Creation time"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Last update time"`
	CreatedBy int       `json:"createdBy" doc:"Creating user ID"`
	UpdatedBy int       `json:"updatedBy" doc:"Last updating user ID"`
	Version   int       `json:"version" doc:"Optimistic locking version"`
}

type BookOutput struct {
	Body BookResponse
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "listBooks",
		Method:      http.MethodGet,
		Path:        "/api/books",
		Summary:     "List the authenticated user's books with optional filters",
		Tags:        []string{"Books"},
		Errors:      []int{400, 401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID: "getBook",
		Method:      http.MethodGet,
		Path:        "/api/books/{id}",
		Summary:     "Get a book owned by the authenticated user",
		Tags:        []string{"Books"},
		Errors:      []int{400, 401, 404, 500, 503},
		Security:    security,
	}, handler.get)
	huma.Register(api, huma.Operation{
		OperationID:   "createBook",
		Method:        http.MethodPost,
		Path:          "/api/books",
		Summary:       "Register a book for the authenticated user",
		Tags:          []string{"Books"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 500, 503},
		Security:      security,
	}, handler.create)
	huma.Register(api, huma.Operation{
		OperationID: "updateBook",
		Method:      http.MethodPut,
		Path:        "/api/books/{id}",
		Summary:     "Update a book owned by the authenticated user",
		Tags:        []string{"Books"},
		Errors:      []int{400, 401, 404, 409, 500, 503},
		Security:    security,
	}, handler.update)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteBook",
		Method:        http.MethodDelete,
		Path:          "/api/books/{id}",
		Summary:       "Delete a book owned by the authenticated user",
		Tags:          []string{"Books"},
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
		return nil, huma.Error503ServiceUnavailable("book service is not configured")
	}
	var authorID *int
	if request.AuthorID.IsSet {
		authorID = &request.AuthorID.Value
	}
	var isAdult *bool
	if request.IsAdult.IsSet {
		isAdult = &request.IsAdult.Value
	}
	var genreCode *int
	if request.Genre.IsSet {
		genreCode = &request.Genre.Value
	}
	books, err := h.service.List(ctx, principal.ID, genreCode, authorID, isAdult)
	if err != nil {
		return nil, bookError(err)
	}
	output := &ListOutput{Body: make([]BookResponse, 0, len(books))}
	for _, book := range books {
		output.Body = append(output.Body, toResponse(book))
	}
	return output, nil
}

func (h *Handler) get(ctx context.Context, request *GetInput) (*BookOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book service is not configured")
	}
	book, err := h.service.Get(ctx, request.ID, principal.ID)
	if err != nil {
		return nil, bookError(err)
	}
	return &BookOutput{Body: toResponse(book)}, nil
}

func (h *Handler) create(ctx context.Context, request *CreateInput) (*BookOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book service is not configured")
	}
	input := request.Body
	book, err := h.service.Create(ctx, input.Name, input.AuthorID, input.Link, input.Note, input.Genre, input.IsAdult, principal.ID)
	if err != nil {
		return nil, bookError(err)
	}
	return &BookOutput{Body: toResponse(book)}, nil
}

func (h *Handler) update(ctx context.Context, request *UpdateInput) (*BookOutput, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book service is not configured")
	}
	input := request.Body
	book, err := h.service.Update(
		ctx,
		request.ID,
		input.Name,
		input.AuthorID,
		input.Link,
		input.Note,
		input.Genre,
		input.IsAdult,
		input.Version,
		principal.ID,
	)
	if err != nil {
		return nil, bookError(err)
	}
	return &BookOutput{Body: toResponse(book)}, nil
}

func (h *Handler) delete(ctx context.Context, request *GetInput) (*struct{}, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return nil, huma.Error503ServiceUnavailable("book service is not configured")
	}
	if err := h.service.Delete(ctx, request.ID, principal.ID); err != nil {
		return nil, bookError(err)
	}
	return nil, nil
}

func bookError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidBook):
		return huma.Error400BadRequest("invalid book data")
	case errors.Is(err, ErrBookNotFound):
		return huma.Error404NotFound("book not found")
	case errors.Is(err, ErrVersionConflict):
		return huma.Error409Conflict("book has been updated; reload and retry")
	default:
		slog.Error("manage book", "err", err)
		return huma.Error500InternalServerError("could not manage book")
	}
}

func toResponse(book Book) BookResponse {
	return BookResponse{
		ID:        book.ID,
		Name:      book.Name,
		AuthorID:  book.AuthorID,
		Link:      book.Link,
		Note:      book.Note,
		Genre:     int(book.Genre),
		IsAdult:   book.IsAdult,
		CreatedAt: book.CreatedAt,
		UpdatedAt: book.UpdatedAt,
		CreatedBy: book.CreatedBy,
		UpdatedBy: book.UpdatedBy,
		Version:   book.Version,
	}
}
