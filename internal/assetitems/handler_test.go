package assetitems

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

type handlerTestRepository struct{ items []AssetItem }

func (r *handlerTestRepository) List(_ context.Context, owner int) ([]AssetItem, error) {
	result := []AssetItem{}
	for _, item := range r.items {
		if item.CreatedBy == owner {
			result = append(result, item)
		}
	}
	return result, nil
}

func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (AssetItem, error) {
	for _, item := range r.items {
		if item.ID == id && item.CreatedBy == owner {
			return item, nil
		}
	}
	return AssetItem{}, ErrNotFound
}

func (r *handlerTestRepository) Save(_ context.Context, item AssetItem, owner int) (AssetItem, error) {
	if item.ID == 0 {
		item.ID, item.CreatedBy, item.UpdatedBy = len(r.items)+1, owner, owner
		item.CreatedAt, item.UpdatedAt = time.Now(), time.Now()
		r.items = append(r.items, item)
		return item, nil
	}
	for i := range r.items {
		current := &r.items[i]
		if current.ID != item.ID || current.CreatedBy != owner {
			continue
		}
		if current.Version != item.Version {
			return AssetItem{}, ErrConflict
		}
		item.CreatedBy, item.CreatedAt = current.CreatedBy, current.CreatedAt
		item.UpdatedBy, item.UpdatedAt, item.Version = owner, time.Now(), current.Version+1
		*current = item
		return item, nil
	}
	return AssetItem{}, ErrNotFound
}

func (r *handlerTestRepository) Delete(_ context.Context, id, owner int) error {
	for i, item := range r.items {
		if item.ID == id && item.CreatedBy == owner {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestAssetItemAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	note := "ordinary deposit"
	repository := &handlerTestRepository{items: []AssetItem{
		{ID: 1, Category: "SAVING", Name: "MUFG", Note: &note, CreatedBy: 42},
		{ID: 2, Category: "INVESTMENT", Name: "Other", CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/asset-items")(mux)

	response := performAssetItemRequest(handler, token, http.MethodGet, "/api/asset-items", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []AssetItem
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performAssetItemRequest(handler, token, http.MethodGet, "/api/asset-items/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performAssetItemRequest(handler, token, http.MethodPost, "/api/asset-items", `{"category":"INVESTMENT","name":"Index Fund","note":"S&P500"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.items[len(repository.items)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Category != "INVESTMENT" {
		t.Fatalf("created asset item=%+v", created)
	}
	for _, category := range []string{"SAVING", "INVESTMENT"} {
		response = performAssetItemRequest(handler, token, http.MethodPost, "/api/asset-items", `{"category":"`+category+`","name":"Item-`+category+`"}`)
		if response.Code != http.StatusCreated {
			t.Errorf("create with category %q status=%d body=%s", category, response.Code, response.Body)
		}
	}
	count := len(repository.items)
	response = performAssetItemRequest(handler, token, http.MethodPost, "/api/asset-items", `{"category":"UNKNOWN","name":"Invalid"}`)
	if response.Code != http.StatusUnprocessableEntity || len(repository.items) != count {
		t.Fatalf("invalid category status=%d items=%d want status=422 items=%d", response.Code, len(repository.items), count)
	}
	response = performAssetItemRequest(handler, token, http.MethodPost, "/api/asset-items", `{"category":"SAVING","name":"   "}`)
	if response.Code != http.StatusBadRequest || len(repository.items) != count {
		t.Fatalf("blank name status=%d items=%d want status=400 items=%d", response.Code, len(repository.items), count)
	}
	response = performAssetItemRequest(handler, token, http.MethodPut, "/api/asset-items/1", `{"category":"INVESTMENT","name":"Updated","note":"revised","version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.items[0].Version != 1 || repository.items[0].Name != "Updated" || repository.items[0].Category != "INVESTMENT" {
		t.Fatalf("updated asset item=%+v", repository.items[0])
	}
	response = performAssetItemRequest(handler, token, http.MethodDelete, "/api/asset-items/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestAssetItemAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/asset-items")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/asset-items", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performAssetItemRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
