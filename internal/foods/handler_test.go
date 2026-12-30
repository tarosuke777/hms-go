package foods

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

type handlerTestRepository struct{ foods []Food }

func (r *handlerTestRepository) List(_ context.Context, owner int) ([]Food, error) {
	result := []Food{}
	for _, food := range r.foods {
		if food.CreatedBy == owner {
			result = append(result, food)
		}
	}
	return result, nil
}
func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (Food, error) {
	for _, food := range r.foods {
		if food.ID == id && food.CreatedBy == owner {
			return food, nil
		}
	}
	return Food{}, ErrNotFound
}
func (r *handlerTestRepository) Save(_ context.Context, food Food, owner int) (Food, error) {
	if food.ID == 0 {
		food.ID, food.CreatedBy, food.UpdatedBy = 3, owner, owner
		food.CreatedAt, food.UpdatedAt = time.Now(), time.Now()
		r.foods = append(r.foods, food)
		return food, nil
	}
	for i := range r.foods {
		current := &r.foods[i]
		if current.ID != food.ID || current.CreatedBy != owner {
			continue
		}
		if current.Version != food.Version {
			return Food{}, ErrConflict
		}
		food.CreatedBy, food.CreatedAt = current.CreatedBy, current.CreatedAt
		food.UpdatedBy, food.UpdatedAt, food.Version = owner, time.Now(), current.Version+1
		*current = food
		return food, nil
	}
	return Food{}, ErrNotFound
}
func (r *handlerTestRepository) Delete(_ context.Context, id, owner int) error {
	for i, food := range r.foods {
		if food.ID == id && food.CreatedBy == owner {
			r.foods = append(r.foods[:i], r.foods[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestFoodAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	repository := &handlerTestRepository{foods: []Food{{ID: 1, Name: "Owned", CreatedBy: 42}, {ID: 2, Name: "Other", CreatedBy: 99}}}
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/foods")(mux)

	response := performFoodRequest(handler, token, http.MethodGet, "/api/foods", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []Food
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performFoodRequest(handler, token, http.MethodGet, "/api/foods/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performFoodRequest(handler, token, http.MethodPost, "/api/foods", `{"name":"New food","caloriesKcal":120.5,"proteinG":8,"fatG":4,"carbsG":10}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.foods[len(repository.foods)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.CaloriesKcal != 120.5 {
		t.Fatalf("created food=%+v", created)
	}
	response = performFoodRequest(handler, token, http.MethodPut, "/api/foods/1", `{"name":"Updated","caloriesKcal":200,"proteinG":9,"fatG":2,"carbsG":30,"version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.foods[0].Version != 1 || repository.foods[0].Name != "Updated" {
		t.Fatalf("updated food=%+v", repository.foods[0])
	}
	response = performFoodRequest(handler, token, http.MethodDelete, "/api/foods/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestFoodAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/foods")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/foods", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performFoodRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
