package meallogs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"hms/internal/auth"
)

type testFood struct {
	caloriesKcal float64
	proteinG     float64
	fatG         float64
	carbsG       float64
}

type handlerTestRepository struct {
	logs  []MealLog
	foods map[int]testFood
}

func (r *handlerTestRepository) List(_ context.Context, owner int, date *string) ([]MealLog, error) {
	result := []MealLog{}
	for _, log := range r.logs {
		if log.CreatedBy == owner && (date == nil || log.EatenDate == *date) {
			result = append(result, log)
		}
	}
	return result, nil
}
func (r *handlerTestRepository) DailySummary(_ context.Context, owner int, startDate, endDate *string) ([]DailyNutritionSummary, error) {
	totals := map[string]*DailyNutritionSummary{}
	for _, log := range r.logs {
		if log.CreatedBy != owner {
			continue
		}
		if startDate != nil && log.EatenDate < *startDate {
			continue
		}
		if endDate != nil && log.EatenDate > *endDate {
			continue
		}
		food, ok := r.foods[log.FoodID]
		if !ok {
			continue
		}
		summary, exists := totals[log.EatenDate]
		if !exists {
			summary = &DailyNutritionSummary{EatenDate: log.EatenDate}
			totals[log.EatenDate] = summary
		}
		summary.CaloriesKcal += food.caloriesKcal
		summary.ProteinG += food.proteinG
		summary.FatG += food.fatG
		summary.CarbsG += food.carbsG
	}
	result := make([]DailyNutritionSummary, 0, len(totals))
	for _, summary := range totals {
		result = append(result, *summary)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].EatenDate > result[j].EatenDate
	})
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
	response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"dinner","note":"sample"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.logs[len(repository.logs)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.FoodID != 13 || created.MealType == nil || *created.MealType != "dinner" {
		t.Fatalf("created meal log=%+v", created)
	}
	for _, mealType := range []string{"breakfast", "lunch", "dinner", "snack"} {
		response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"`+mealType+`"}`)
		if response.Code != http.StatusCreated {
			t.Errorf("create with mealType %q status=%d body=%s", mealType, response.Code, response.Body)
		}
	}
	count := len(repository.logs)
	response = performMealLogRequest(handler, token, http.MethodPost, "/api/meal-logs", `{"eatenDate":"2026-12-30","foodId":13,"mealType":"brunch"}`)
	if response.Code != http.StatusUnprocessableEntity || len(repository.logs) != count {
		t.Fatalf("invalid meal type status=%d logs=%d want status=422 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performMealLogRequest(handler, token, http.MethodPut, "/api/meal-logs/1", `{"eatenDate":"2026-12-29","foodId":14,"mealType":"breakfast","version":0}`)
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

func TestMealLogDailySummaryAPI(t *testing.T) {
	repository := &handlerTestRepository{
		logs: []MealLog{
			{ID: 1, EatenDate: "2026-12-30", FoodID: 11, CreatedBy: 42},
			{ID: 2, EatenDate: "2026-12-30", FoodID: 12, CreatedBy: 42},
			{ID: 3, EatenDate: "2026-12-29", FoodID: 11, CreatedBy: 42},
			{ID: 4, EatenDate: "2026-12-30", FoodID: 12, CreatedBy: 99},
		},
		foods: map[int]testFood{
			11: {caloriesKcal: 300.5, proteinG: 20.25, fatG: 10.5, carbsG: 30.75},
			12: {caloriesKcal: 450.25, proteinG: 30.0, fatG: 15.25, carbsG: 40.0},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/meal-logs")(mux)

	response := performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs/daily-summary", "")
	if response.Code != http.StatusOK {
		t.Fatalf("daily summary status=%d body=%s", response.Code, response.Body)
	}
	var summaries []DailyNutritionSummary
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil {
		t.Fatalf("unmarshal=%v body=%s", err, response.Body)
	}
	if len(summaries) != 2 {
		t.Fatalf("summaries=%+v want 2 entries", summaries)
	}
	want := []DailyNutritionSummary{
		{EatenDate: "2026-12-30", CaloriesKcal: 750.75, ProteinG: 50.25, FatG: 25.75, CarbsG: 70.75},
		{EatenDate: "2026-12-29", CaloriesKcal: 300.5, ProteinG: 20.25, FatG: 10.5, CarbsG: 30.75},
	}
	for i := range want {
		if summaries[i] != want[i] {
			t.Fatalf("summaries[%d]=%+v want %+v", i, summaries[i], want[i])
		}
	}

	response = performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs/daily-summary?startDate=2026-12-30&endDate=2026-12-30", "")
	if response.Code != http.StatusOK {
		t.Fatalf("filtered summary status=%d body=%s", response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 || summaries[0].EatenDate != "2026-12-30" {
		t.Fatalf("filtered summaries=%+v err=%v", summaries, err)
	}

	response = performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs/daily-summary?startDate=2026-12-31&endDate=2026-12-30", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reversed range status=%d body=%s", response.Code, response.Body)
	}

	response = performMealLogRequest(handler, token, http.MethodGet, "/api/meal-logs/daily-summary?startDate=invalid", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status=%d body=%s", response.Code, response.Body)
	}

	unauth := httptest.NewRecorder()
	handler.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/meal-logs/daily-summary", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d, want 401", unauth.Code)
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
