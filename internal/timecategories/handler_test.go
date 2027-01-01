package timecategories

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

type handlerTestRepository struct{ categories []TimeCategory }

func (r *handlerTestRepository) List(_ context.Context, owner int) ([]TimeCategory, error) {
	result := []TimeCategory{}
	for _, category := range r.categories {
		if category.CreatedBy == owner {
			result = append(result, category)
		}
	}
	return result, nil
}

func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (TimeCategory, error) {
	for _, category := range r.categories {
		if category.ID == id && category.CreatedBy == owner {
			return category, nil
		}
	}
	return TimeCategory{}, ErrNotFound
}

func (r *handlerTestRepository) Save(_ context.Context, category TimeCategory, owner int) (TimeCategory, error) {
	if category.ID == 0 {
		category.ID, category.CreatedBy, category.UpdatedBy = len(r.categories)+1, owner, owner
		category.CreatedAt, category.UpdatedAt = time.Now(), time.Now()
		r.categories = append(r.categories, category)
		return category, nil
	}
	for i := range r.categories {
		current := &r.categories[i]
		if current.ID != category.ID || current.CreatedBy != owner {
			continue
		}
		if current.Version != category.Version {
			return TimeCategory{}, ErrConflict
		}
		category.CreatedBy, category.CreatedAt = current.CreatedBy, current.CreatedAt
		category.UpdatedBy, category.UpdatedAt, category.Version = owner, time.Now(), current.Version+1
		*current = category
		return category, nil
	}
	return TimeCategory{}, ErrNotFound
}

func (r *handlerTestRepository) Delete(_ context.Context, id, owner int) error {
	for i, category := range r.categories {
		if category.ID == id && category.CreatedBy == owner {
			r.categories = append(r.categories[:i], r.categories[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestTimeCategoryAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	repository := &handlerTestRepository{categories: []TimeCategory{
		{ID: 1, Name: "Reading", GroupCode: "advance", CreatedBy: 42},
		{ID: 2, Name: "Other", GroupCode: "leisure", CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/time-categories")(mux)

	response := performTimeCategoryRequest(handler, token, http.MethodGet, "/api/time-categories", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []TimeCategory
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performTimeCategoryRequest(handler, token, http.MethodGet, "/api/time-categories/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performTimeCategoryRequest(handler, token, http.MethodPost, "/api/time-categories", `{"name":"Training","groupCode":"condition"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.categories[len(repository.categories)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.GroupCode != "condition" {
		t.Fatalf("created time category=%+v", created)
	}
	for _, groupCode := range []string{"advance", "condition", "leisure"} {
		response = performTimeCategoryRequest(handler, token, http.MethodPost, "/api/time-categories", `{"name":"Cat-`+groupCode+`","groupCode":"`+groupCode+`"}`)
		if response.Code != http.StatusCreated {
			t.Errorf("create with groupCode %q status=%d body=%s", groupCode, response.Code, response.Body)
		}
	}
	count := len(repository.categories)
	response = performTimeCategoryRequest(handler, token, http.MethodPost, "/api/time-categories", `{"name":"Invalid","groupCode":"unknown"}`)
	if response.Code != http.StatusUnprocessableEntity || len(repository.categories) != count {
		t.Fatalf("invalid groupCode status=%d categories=%d want status=422 categories=%d", response.Code, len(repository.categories), count)
	}
	response = performTimeCategoryRequest(handler, token, http.MethodPost, "/api/time-categories", `{"name":"   ","groupCode":"advance"}`)
	if response.Code != http.StatusBadRequest || len(repository.categories) != count {
		t.Fatalf("blank name status=%d categories=%d want status=400 categories=%d", response.Code, len(repository.categories), count)
	}
	response = performTimeCategoryRequest(handler, token, http.MethodPut, "/api/time-categories/1", `{"name":"Updated","groupCode":"leisure","version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.categories[0].Version != 1 || repository.categories[0].Name != "Updated" || repository.categories[0].GroupCode != "leisure" {
		t.Fatalf("updated time category=%+v", repository.categories[0])
	}
	response = performTimeCategoryRequest(handler, token, http.MethodDelete, "/api/time-categories/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestTimeCategoryAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/time-categories")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/time-categories", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performTimeCategoryRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
