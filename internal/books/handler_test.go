package books

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"hms/internal/auth"
)

type testRepository struct {
	books []Book
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int, filterGenreCode, authorID *int, isAdult *bool) ([]Book, error) {
	result := make([]Book, 0)
	for _, book := range r.books {
		if book.CreatedBy != ownerID {
			continue
		}
		if filterGenreCode != nil && int(book.Genre) != *filterGenreCode {
			continue
		}
		if authorID != nil && (book.AuthorID == nil || *book.AuthorID != *authorID) {
			continue
		}
		if isAdult != nil && book.IsAdult != *isAdult {
			continue
		}
		result = append(result, book)
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Book, error) {
	for _, book := range r.books {
		if book.ID == id && book.CreatedBy == ownerID {
			return book, nil
		}
	}
	return Book{}, ErrBookNotFound
}

func (r *testRepository) Create(_ context.Context, name string, authorID int, link, note *string, genreCode int, isAdult bool, ownerID int) (Book, error) {
	now := time.Now()
	author := authorID
	book := Book{
		ID:        4,
		Name:      name,
		AuthorID:  &author,
		Link:      link,
		Note:      note,
		Genre:     Genre(genreCode),
		IsAdult:   isAdult,
		CreatedAt: now,
		UpdatedAt: now,
		CreatedBy: ownerID,
		UpdatedBy: ownerID,
	}
	r.books = append(r.books, book)
	return book, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, authorID int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Book, error) {
	for index := range r.books {
		book := &r.books[index]
		if book.ID != id || book.CreatedBy != ownerID {
			continue
		}
		if book.Version != version {
			return Book{}, ErrVersionConflict
		}
		book.Name = name
		book.AuthorID = intPointer(authorID)
		book.Link = link
		book.Note = note
		book.Genre = Genre(genreCode)
		book.IsAdult = isAdult
		book.UpdatedBy = ownerID
		book.UpdatedAt = time.Now()
		book.Version++
		return *book, nil
	}
	return Book{}, ErrBookNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, book := range r.books {
		if book.ID == id && book.CreatedBy == ownerID {
			r.books = append(r.books[:index], r.books[index+1:]...)
			return nil
		}
	}
	return ErrBookNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestBookAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{
		books: []Book{
			{ID: 1, Name: "Technical book", AuthorID: intPointer(7), Genre: GenreTechnical, CreatedBy: 42, Version: 0},
			{ID: 2, Name: "Adult manga", AuthorID: intPointer(8), Genre: GenreManga, IsAdult: true, CreatedBy: 42, Version: 0},
			{ID: 3, Name: "Other user's book", AuthorID: intPointer(7), Genre: GenreTechnical, CreatedBy: 99, Version: 0},
		},
	}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(repository)))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.GenerateAccessToken("general")
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/books")(mux)

	listResponse := performRequest(handler, token, http.MethodGet, "/api/books", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []BookResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode book list: %v", err)
	}
	if len(list) != 2 || list[0].ID != 1 || list[1].ID != 2 {
		t.Fatalf("book list = %+v, want books owned by user 42", list)
	}

	filteredResponse := performRequest(handler, token, http.MethodGet, "/api/books?genre=1&authorId=7&isAdult=false", "")
	if filteredResponse.Code != http.StatusOK {
		t.Fatalf("filtered list status = %d, want %d; body=%s", filteredResponse.Code, http.StatusOK, filteredResponse.Body)
	}
	var filtered []BookResponse
	if err := json.Unmarshal(filteredResponse.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("decode filtered book list: %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != 1 {
		t.Fatalf("filtered list = %+v, want only book 1", filtered)
	}
	invalidFilterResponse := performRequest(handler, token, http.MethodGet, "/api/books?genre=5", "")
	if invalidFilterResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid genre status = %d, want %d", invalidFilterResponse.Code, http.StatusBadRequest)
	}
	foreignResponse := performRequest(handler, token, http.MethodGet, "/api/books/3", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign book status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performRequest(handler, token, http.MethodPost, "/api/books",
		`{"name":"New book","authorId":7,"genre":3,"link":"https://example.test/book","note":"Example note"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse BookResponse
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created book: %v", err)
	}
	if createdResponse.Genre != 3 {
		t.Fatalf("created response genre = %d, want code 3", createdResponse.Genre)
	}
	created := repository.books[len(repository.books)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Genre != GenreNovel || created.AuthorID == nil || *created.AuthorID != 7 {
		t.Fatalf("created book = %+v; want owner 42, author 7, and genre code 3", created)
	}

	updateResponse := performRequest(handler, token, http.MethodPut, "/api/books/1",
		`{"name":"Updated book","authorId":7,"genre":2,"isAdult":true,"version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.books[0].UpdatedBy != 42 || repository.books[0].Version != 1 || repository.books[0].Genre != GenreManga {
		t.Fatalf("updated book = %+v; want updater 42, version 1, and MANGA genre", repository.books[0])
	}

	deleteResponse := performRequest(handler, token, http.MethodDelete, "/api/books/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestBookAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/books")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/books", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func performRequest(handler http.Handler, token string, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func intPointer(value int) *int {
	return &value
}
