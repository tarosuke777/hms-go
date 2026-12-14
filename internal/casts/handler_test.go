package casts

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
	items []Cast
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]Cast, error) {
	result := make([]Cast, 0)
	for _, item := range r.items {
		if item.CreatedBy == ownerID {
			result = append(result, item)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Cast, error) {
	for _, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			return item, nil
		}
	}
	return Cast{}, ErrCastNotFound
}

func (r *testRepository) Create(_ context.Context, name string, link *string, ownerID int) (Cast, error) {
	now := time.Now()
	item := Cast{ID: 3, Name: name, Link: link, CreatedAt: now, UpdatedAt: now, CreatedBy: ownerID, UpdatedBy: ownerID}
	r.items = append(r.items, item)
	return item, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, link *string, version, ownerID int) (Cast, error) {
	for i := range r.items {
		item := &r.items[i]
		if item.ID != id || item.CreatedBy != ownerID {
			continue
		}
		if item.Version != version {
			return Cast{}, ErrVersionConflict
		}
		item.Name, item.Link, item.UpdatedBy = name, link, ownerID
		item.UpdatedAt = time.Now()
		item.Version++
		return *item, nil
	}
	return Cast{}, ErrCastNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for i, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return ErrCastNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestCastAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{items: []Cast{
		{ID: 1, Name: "My cast", CreatedBy: 42},
		{ID: 2, Name: "Other user's cast", CreatedBy: 99},
	}}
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/casts")(mux)

	listResponse := performCastRequest(handler, token, http.MethodGet, "/api/casts", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []CastResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode cast list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("cast list = %+v, want only cast owned by user 42", list)
	}

	foreignResponse := performCastRequest(handler, token, http.MethodGet, "/api/casts/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign cast status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performCastRequest(handler, token, http.MethodPost, "/api/casts", `{"name":"New cast","link":"https://example.test/cast"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	created := repository.items[len(repository.items)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Name != "New cast" {
		t.Fatalf("created cast = %+v; want audit IDs 42", created)
	}

	updateResponse := performCastRequest(handler, token, http.MethodPut, "/api/casts/1", `{"name":"Updated cast","version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.items[0].Version != 1 || repository.items[0].UpdatedBy != 42 {
		t.Fatalf("updated cast = %+v; want version 1 and updater 42", repository.items[0])
	}

	deleteResponse := performCastRequest(handler, token, http.MethodDelete, "/api/casts/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestCastAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/casts")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/casts", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func performCastRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
