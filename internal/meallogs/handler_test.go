package meallogs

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

type handlerTestRepository struct{ logs []MealLog }

func (r *handlerTestRepository) List(_ context.Context, owner int, date *string) ([]MealLog, error) {
	result := []MealLog{}
	for _, log := range r.logs {
		if log.CreatedBy == owner && (date == nil || log.EatenDate == *date) {
			result = append(result, log)
		}
	}
	return result, nil
}
func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (MealLog, error) {
	for _, log := range r.logs {
		if log.ID == id && log.CreatedBy == owner {
			return log, nil
		}
	}
	return MealLog{}, ErrNotFound
}
func (r *handlerTestRepository) Save(_ context.Context, log MealLog, owner int) (MealLog, error) {
	if log.ID == 0 {
		log.ID, log.CreatedBy, log.UpdatedBy = 3, owner, owner
		log.CreatedAt, log.UpdatedAt = time.Now(), time.Now()
		r.logs = append(r.logs, log)
		return log, nil
	}
	for i := range r.logs {
		current := &r.logs[i]
		if current.ID != log.ID || current.CreatedBy != owner {
			continue
		}
		if current.Version != log.Version {
			return MealLog{}, ErrConflict
		}
		log.CreatedBy, log.CreatedAt = current.CreatedBy, current.CreatedAt
		log.UpdatedBy, log.UpdatedAt, log.Version = owner, time.Now(), current.Version+1
		*current = log
		return log, nil
	}
	return MealLog{}, ErrNotFound
}
func (r *handlerTestRepository) Delete(_ context.Context, id, owner int) error {
	for i, log := range r.logs {
		if log.ID == id && log.CreatedBy == owner {
			r.logs = append(r.logs[:i], r.logs[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestMealLogAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	mealType := "lunch"
	repository := &handlerTestRepository{logs: []MealLog{{ID: 1, EatenDate: "2026-12-30", FoodID: 11, MealType: &mealType, CreatedBy: 42}, {ID: 2, EatenDate: "2026-12-30", FoodID: 12, CreatedBy: 99}}}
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/meal-logs")(mux)

	response := performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs?eatenDate=2026-12-30", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []MealLog
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"dinner","isEstimated":true,"note":"sample"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.logs[len(repository.logs)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.FoodID != 13 || created.MealType == nil || *created.MealType != "dinner" {
		t.Fatalf("created meal log=%+v", created)
	}
	for _, mealType := range []string{"breakfast", "lunch", "dinner", "snack"} {
		response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"`+mealType+`","isEstimated":false}`)
		if response.Code != http.StatusCreated {
			t.Errorf("create with mealType %q status=%d body=%s", mealType, response.Code, response.Body)
		}
	}
	count := len(repository.logs)
	response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"brunch","isEstimated":false}`)
	if response.Code != http.StatusUnprocessableEntity || len(repository.logs) != count {
		t.Fatalf("invalid meal type status=%d logs=%d want status=422 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performMealLogRequest(handler, token, http.MethodPut, "/api/meal-logs/1", `{"eatenDate":"2026-12-29","foodId":14,"mealType":"breakfast","isEstimated":false,"version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.logs[0].Version != 1 || repository.logs[0].EatenDate != "2026-12-29" {
		t.Fatalf("updated meal log=%+v", repository.logs[0])
	}
	response = performMealLogRequest(handler, token, http.MethodDelete, "/api/meal-logs/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestMealLogAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/meal-logs")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/meal-logs", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performMealLogRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
