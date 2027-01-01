package timelogs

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
	logs       []TimeLog
	categories map[int]string
}

func (r *handlerTestRepository) List(_ context.Context, owner int, date *string) ([]TimeLog, error) {
	result := []TimeLog{}
	for _, log := range r.logs {
		if log.CreatedBy == owner && (date == nil || log.LogDate == *date) {
			result = append(result, log)
		}
	}
	return result, nil
}

func (r *handlerTestRepository) DailySummary(_ context.Context, owner int, startDate, endDate *string) ([]DailyTimeSummary, error) {
	totals := map[string]*DailyTimeSummary{}
	for _, log := range r.logs {
		if log.CreatedBy != owner {
			continue
		}
		if startDate != nil && log.LogDate < *startDate {
			continue
		}
		if endDate != nil && log.LogDate > *endDate {
			continue
		}
		groupCode, ok := r.categories[log.CategoryID]
		if !ok {
			continue
		}
		summary, exists := totals[log.LogDate]
		if !exists {
			summary = &DailyTimeSummary{LogDate: log.LogDate}
			totals[log.LogDate] = summary
		}
		total := log.Minutes*60 + log.Seconds
		summary.TotalSeconds += total
		switch groupCode {
		case "advance":
			summary.AdvanceSeconds += total
		case "condition":
			summary.ConditionSeconds += total
		case "leisure":
			summary.LeisureSeconds += total
		}
	}
	result := make([]DailyTimeSummary, 0, len(totals))
	for _, summary := range totals {
		result = append(result, *summary)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LogDate > result[j].LogDate
	})
	return result, nil
}

func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (TimeLog, error) {
	for _, log := range r.logs {
		if log.ID == id && log.CreatedBy == owner {
			return log, nil
		}
	}
	return TimeLog{}, ErrNotFound
}

func (r *handlerTestRepository) Save(_ context.Context, log TimeLog, owner int) (TimeLog, error) {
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
			return TimeLog{}, ErrConflict
		}
		log.CreatedBy, log.CreatedAt = current.CreatedBy, current.CreatedAt
		log.UpdatedBy, log.UpdatedAt, log.Version = owner, time.Now(), current.Version+1
		*current = log
		return log, nil
	}
	return TimeLog{}, ErrNotFound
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

func TestTimeLogAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	memo := "reading"
	repository := &handlerTestRepository{logs: []TimeLog{
		{ID: 1, CategoryID: 11, LogDate: "2026-12-30", Minutes: 45, Seconds: 30, Memo: &memo, CreatedBy: 42},
		{ID: 2, CategoryID: 12, LogDate: "2026-12-30", Minutes: 20, CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/time-logs")(mux)

	response := performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs?logDate=2026-12-30", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []TimeLog
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs?logDate=invalid", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid date filter status=%d body=%s", response.Code, response.Body)
	}
	response = performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performTimeLogRequest(handler, token, http.MethodPost, "/api/time-logs", `{"categoryId":13,"logDate":"2026-12-30","minutes":60,"seconds":15,"memo":"sample"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.logs[len(repository.logs)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.CategoryID != 13 || created.Minutes != 60 || created.Seconds != 15 {
		t.Fatalf("created time log=%+v", created)
	}
	count := len(repository.logs)
	response = performTimeLogRequest(handler, token, http.MethodPost, "/api/time-logs", `{"categoryId":13,"logDate":"2026-12-30","minutes":10,"seconds":60}`)
	if response.Code != http.StatusBadRequest || len(repository.logs) != count {
		t.Fatalf("invalid seconds status=%d logs=%d want status=400 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performTimeLogRequest(handler, token, http.MethodPost, "/api/time-logs", `{"categoryId":13,"logDate":"2026-12-30","minutes":-1,"seconds":0}`)
	if response.Code != http.StatusBadRequest || len(repository.logs) != count {
		t.Fatalf("negative minutes status=%d logs=%d want status=400 logs=%d", response.Code, len(repository.logs), count)
	}
	response = performTimeLogRequest(handler, token, http.MethodPut, "/api/time-logs/1", `{"categoryId":14,"logDate":"2026-12-29","minutes":30,"seconds":5,"version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.logs[0].Version != 1 || repository.logs[0].LogDate != "2026-12-29" || repository.logs[0].Minutes != 30 || repository.logs[0].Seconds != 5 {
		t.Fatalf("updated time log=%+v", repository.logs[0])
	}
	response = performTimeLogRequest(handler, token, http.MethodDelete, "/api/time-logs/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestTimeLogDailySummaryAPI(t *testing.T) {
	repository := &handlerTestRepository{
		logs: []TimeLog{
			{ID: 1, CategoryID: 11, LogDate: "2026-12-30", Minutes: 45, Seconds: 40, CreatedBy: 42},
			{ID: 2, CategoryID: 12, LogDate: "2026-12-30", Minutes: 20, Seconds: 30, CreatedBy: 42},
			{ID: 3, CategoryID: 13, LogDate: "2026-12-30", Minutes: 10, Seconds: 5, CreatedBy: 42},
			{ID: 4, CategoryID: 11, LogDate: "2026-12-29", Minutes: 30, Seconds: 0, CreatedBy: 42},
			{ID: 5, CategoryID: 12, LogDate: "2026-12-30", Minutes: 90, Seconds: 0, CreatedBy: 99},
		},
		categories: map[int]string{
			11: "advance",
			12: "condition",
			13: "leisure",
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/time-logs")(mux)

	response := performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs/daily-summary", "")
	if response.Code != http.StatusOK {
		t.Fatalf("daily summary status=%d body=%s", response.Code, response.Body)
	}
	var summaries []DailyTimeSummary
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil {
		t.Fatalf("unmarshal=%v body=%s", err, response.Body)
	}
	if len(summaries) != 2 {
		t.Fatalf("summaries=%+v want 2 entries", summaries)
	}
	want := []DailyTimeSummary{
		{LogDate: "2026-12-30", TotalSeconds: 4575, AdvanceSeconds: 2740, ConditionSeconds: 1230, LeisureSeconds: 605},
		{LogDate: "2026-12-29", TotalSeconds: 1800, AdvanceSeconds: 1800, ConditionSeconds: 0, LeisureSeconds: 0},
	}
	for i := range want {
		if summaries[i] != want[i] {
			t.Fatalf("summaries[%d]=%+v want %+v", i, summaries[i], want[i])
		}
	}

	response = performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs/daily-summary?startDate=2026-12-30&endDate=2026-12-30", "")
	if response.Code != http.StatusOK {
		t.Fatalf("filtered summary status=%d body=%s", response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 || summaries[0].LogDate != "2026-12-30" {
		t.Fatalf("filtered summaries=%+v err=%v", summaries, err)
	}

	response = performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs/daily-summary?startDate=2026-12-31&endDate=2026-12-30", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reversed range status=%d body=%s", response.Code, response.Body)
	}

	response = performTimeLogRequest(handler, token, http.MethodGet, "/api/time-logs/daily-summary?startDate=invalid", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status=%d body=%s", response.Code, response.Body)
	}

	unauth := httptest.NewRecorder()
	handler.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/time-logs/daily-summary", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d, want 401", unauth.Code)
	}
}

func TestTimeLogAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/time-logs")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/time-logs", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performTimeLogRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
