package monthlyassetlogs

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

type handlerTestRepository struct {
	logs  []MonthlyAssetLog
	items map[int]string
}

func (r *handlerTestRepository) List(_ context.Context, owner int, targetMonth *string) ([]MonthlyAssetLog, error) {
	result := []MonthlyAssetLog{}
	for _, log := range r.logs {
		if log.CreatedBy == owner && (targetMonth == nil || log.TargetMonth == *targetMonth) {
			result = append(result, log)
		}
	}
	return result, nil
}

func (r *handlerTestRepository) MonthlySummary(_ context.Context, owner int, startMonth, endMonth *string) ([]MonthlyAssetSummary, error) {
	totals := map[string]*MonthlyAssetSummary{}
	for _, log := range r.logs {
		if log.CreatedBy != owner {
			continue
		}
		if startMonth != nil && log.TargetMonth < *startMonth {
			continue
		}
		if endMonth != nil && log.TargetMonth > *endMonth {
			continue
		}
		category, ok := r.items[log.AssetItemID]
		if !ok {
			continue
		}
		summary, exists := totals[log.TargetMonth]
		if !exists {
			summary = &MonthlyAssetSummary{TargetMonth: log.TargetMonth}
			totals[log.TargetMonth] = summary
		}
		summary.TotalAmount += log.EvaluationAmount
		switch category {
		case "SAVING":
			summary.SavingAmount += log.EvaluationAmount
		case "INVESTMENT":
			summary.InvestmentAmount += log.EvaluationAmount
		}
	}
	result := make([]MonthlyAssetSummary, 0, len(totals))
	for _, summary := range totals {
		result = append(result, *summary)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TargetMonth > result[j].TargetMonth
	})
	return result, nil
}

func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (MonthlyAssetLog, error) {
	for _, log := range r.logs {
		if log.ID == id && log.CreatedBy == owner {
			return log, nil
		}
	}
	return MonthlyAssetLog{}, ErrNotFound
}

func (r *handlerTestRepository) Save(_ context.Context, log MonthlyAssetLog, owner int) (MonthlyAssetLog, error) {
	if log.ID == 0 {
		log.ID, log.CreatedBy, log.UpdatedBy = len(r.logs)+1, owner, owner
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
			return MonthlyAssetLog{}, ErrConflict
		}
		log.CreatedBy, log.CreatedAt = current.CreatedBy, current.CreatedAt
		log.UpdatedBy, log.UpdatedAt, log.Version = owner, time.Now(), current.Version+1
		*current = log
		return log, nil
	}
	return MonthlyAssetLog{}, ErrNotFound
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

func TestMonthlyAssetLogAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	memo := "year-end snapshot"
	repository := &handlerTestRepository{logs: []MonthlyAssetLog{
		{ID: 1, AssetItemID: 11, TargetMonth: "2026-12", EvaluationAmount: 1500000, Memo: &memo, CreatedBy: 42},
		{ID: 2, AssetItemID: 12, TargetMonth: "2026-12", EvaluationAmount: 200000, CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/monthly-asset-logs")(mux)

	response := performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs?targetMonth=2026-12", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []MonthlyAssetLog
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs?targetMonth=2026-13", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid month filter status=%d body=%s", response.Code, response.Body)
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodPost, "/api/monthly-asset-logs", `{"assetItemId":13,"targetMonth":"2026-12","evaluationAmount":3200000,"memo":"bonus"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.logs[len(repository.logs)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.AssetItemID != 13 || created.EvaluationAmount != 3200000 {
		t.Fatalf("created monthly asset log=%+v", created)
	}
	count := len(repository.logs)
	response = performMonthlyAssetLogRequest(handler, token, http.MethodPost, "/api/monthly-asset-logs", `{"assetItemId":13,"targetMonth":"2026-00","evaluationAmount":100}`)
	if response.Code != http.StatusBadRequest || len(repository.logs) != count {
		t.Fatalf("invalid month status=%d logs=%d want status=400 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodPost, "/api/monthly-asset-logs", `{"assetItemId":0,"targetMonth":"2026-12","evaluationAmount":100}`)
	if response.Code != http.StatusBadRequest || len(repository.logs) != count {
		t.Fatalf("invalid assetItemId status=%d logs=%d want status=400 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodPut, "/api/monthly-asset-logs/1", `{"assetItemId":14,"targetMonth":"2026-11","evaluationAmount":1600000,"version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.logs[0].Version != 1 || repository.logs[0].TargetMonth != "2026-11" || repository.logs[0].EvaluationAmount != 1600000 {
		t.Fatalf("updated monthly asset log=%+v", repository.logs[0])
	}
	response = performMonthlyAssetLogRequest(handler, token, http.MethodDelete, "/api/monthly-asset-logs/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestMonthlyAssetLogMonthlySummaryAPI(t *testing.T) {
	repository := &handlerTestRepository{
		logs: []MonthlyAssetLog{
			{ID: 1, AssetItemID: 11, TargetMonth: "2026-12", EvaluationAmount: 1500000, CreatedBy: 42},
			{ID: 2, AssetItemID: 12, TargetMonth: "2026-12", EvaluationAmount: 3200000, CreatedBy: 42},
			{ID: 3, AssetItemID: 11, TargetMonth: "2026-11", EvaluationAmount: 1400000, CreatedBy: 42},
			{ID: 4, AssetItemID: 12, TargetMonth: "2026-12", EvaluationAmount: 9000000, CreatedBy: 99},
		},
		items: map[int]string{
			11: "SAVING",
			12: "INVESTMENT",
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/monthly-asset-logs")(mux)

	response := performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs/monthly-summary", "")
	if response.Code != http.StatusOK {
		t.Fatalf("monthly summary status=%d body=%s", response.Code, response.Body)
	}
	var summaries []MonthlyAssetSummary
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil {
		t.Fatalf("unmarshal=%v body=%s", err, response.Body)
	}
	if len(summaries) != 2 {
		t.Fatalf("summaries=%+v want 2 entries", summaries)
	}
	want := []MonthlyAssetSummary{
		{TargetMonth: "2026-12", TotalAmount: 4700000, SavingAmount: 1500000, InvestmentAmount: 3200000},
		{TargetMonth: "2026-11", TotalAmount: 1400000, SavingAmount: 1400000, InvestmentAmount: 0},
	}
	for i := range want {
		if summaries[i] != want[i] {
			t.Fatalf("summaries[%d]=%+v want %+v", i, summaries[i], want[i])
		}
	}

	response = performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs/monthly-summary?startMonth=2026-12&endMonth=2026-12", "")
	if response.Code != http.StatusOK {
		t.Fatalf("filtered summary status=%d body=%s", response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 || summaries[0].TargetMonth != "2026-12" {
		t.Fatalf("filtered summaries=%+v err=%v", summaries, err)
	}

	response = performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs/monthly-summary?startMonth=2026-12&endMonth=2026-11", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reversed range status=%d body=%s", response.Code, response.Body)
	}

	response = performMonthlyAssetLogRequest(handler, token, http.MethodGet, "/api/monthly-asset-logs/monthly-summary?startMonth=invalid", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid month status=%d body=%s", response.Code, response.Body)
	}

	unauth := httptest.NewRecorder()
	handler.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/monthly-asset-logs/monthly-summary", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d, want 401", unauth.Code)
	}
}

func TestMonthlyAssetLogAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/monthly-asset-logs")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/monthly-asset-logs", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performMonthlyAssetLogRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
