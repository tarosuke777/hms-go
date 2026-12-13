package authors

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
	authors []Author
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]Author, error) {
	result := make([]Author, 0)
	for _, author := range r.authors {
		if author.CreatedBy == ownerID {
			result = append(result, author)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Author, error) {
	for _, author := range r.authors {
		if author.ID == id && author.CreatedBy == ownerID {
			return author, nil
		}
	}
	return Author{}, ErrAuthorNotFound
}

func (r *testRepository) Create(_ context.Context, name string, ownerID int) (Author, error) {
	now := time.Now()
	author := Author{ID: 3, Name: name, CreatedAt: now, UpdatedAt: now, CreatedBy: ownerID, UpdatedBy: ownerID}
	r.authors = append(r.authors, author)
	return author, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, version, ownerID int) (Author, error) {
	for index := range r.authors {
		author := &r.authors[index]
		if author.ID != id || author.CreatedBy != ownerID {
			continue
		}
		if author.Version != version {
			return Author{}, ErrVersionConflict
		}
		author.Name = name
		author.UpdatedBy = ownerID
		author.UpdatedAt = time.Now()
		author.Version++
		return *author, nil
	}
	return Author{}, ErrAuthorNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, author := range r.authors {
		if author.ID == id && author.CreatedBy == ownerID {
			r.authors = append(r.authors[:index], r.authors[index+1:]...)
			return nil
		}
	}
	return ErrAuthorNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestAuthorAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{
		authors: []Author{
			{ID: 1, Name: "Owned", CreatedBy: 42, Version: 0},
			{ID: 2, Name: "Other user's", CreatedBy: 99, Version: 0},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/authors")(mux)

	listResponse := performRequest(handler, token, http.MethodGet, "/api/authors", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []AuthorResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode author list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("author list = %+v, want only author owned by user 42", list)
	}

	foreignResponse := performRequest(handler, token, http.MethodGet, "/api/authors/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign author status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performRequest(handler, token, http.MethodPost, "/api/authors", `{"name":"New author"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	if got := repository.authors[len(repository.authors)-1].CreatedBy; got != 42 {
		t.Fatalf("created_by = %d, want authenticated user ID 42", got)
	}

	updateResponse := performRequest(handler, token, http.MethodPut, "/api/authors/1", `{"name":"Updated","version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.authors[0].UpdatedBy != 42 || repository.authors[0].Version != 1 {
		t.Fatalf("updated author = %+v; want updater 42 and version 1", repository.authors[0])
	}

	deleteResponse := performRequest(handler, token, http.MethodDelete, "/api/authors/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestAuthorAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/authors")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/authors", nil))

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
