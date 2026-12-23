package codinglogs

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
	logs []CodingLog
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]CodingLog, error) {
	result := make([]CodingLog, 0)
	for _, log := range r.logs {
		if log.CreatedBy == ownerID {
			result = append(result, log)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (CodingLog, error) {
	for _, log := range r.logs {
		if log.ID == id && log.CreatedBy == ownerID {
			return log, nil
		}
	}
	return CodingLog{}, ErrCodingLogNotFound
}

func (r *testRepository) Create(_ context.Context, log CodingLog, ownerID int) (CodingLog, error) {
	now := time.Now()
	log.ID = len(r.logs) + 1
	log.CreatedAt = now
	log.UpdatedAt = now
	log.CreatedBy = ownerID
	log.UpdatedBy = ownerID
	r.logs = append(r.logs, log)
	return log, nil
}

func (r *testRepository) Update(_ context.Context, log CodingLog, version, ownerID int) (CodingLog, error) {
	for i := range r.logs {
		current := &r.logs[i]
		if current.ID != log.ID || current.CreatedBy != ownerID {
			continue
		}
		if current.Version != version {
			return CodingLog{}, ErrVersionConflict
		}
		log.CreatedAt = current.CreatedAt
		log.CreatedBy = current.CreatedBy
		log.UpdatedAt = time.Now()
		log.UpdatedBy = ownerID
		log.Version = current.Version + 1
		*current = log
		return log, nil
	}
	return CodingLog{}, ErrCodingLogNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for i, log := range r.logs {
		if log.ID == id && log.CreatedBy == ownerID {
			r.logs = append(r.logs[:i], r.logs[i+1:]...)
			return nil
		}
	}
	return ErrCodingLogNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestCodingLogAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{logs: []CodingLog{
		{ID: 1, ProblemURL: "https://example.test/one", SolvedDate: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), CreatedBy: 42},
		{ID: 2, ProblemURL: "https://example.test/two", SolvedDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/coding-logs")(mux)

	listResponse := performCodingLogRequest(handler, token, http.MethodGet, "/api/coding-logs", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []CodingLogResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode coding log list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("coding log list = %+v, want only log owned by user 42", list)
	}
	foreignResponse := performCodingLogRequest(handler, token, http.MethodGet, "/api/coding-logs/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign coding log status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}
	invalidDateResponse := performCodingLogRequest(handler, token, http.MethodPost, "/api/coding-logs",
		`{"problemUrl":"https://example.test/new","solvedDate":"not-a-date"}`)
	if invalidDateResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status = %d, want %d", invalidDateResponse.Code, http.StatusBadRequest)
	}

	createResponse := performCodingLogRequest(handler, token, http.MethodPost, "/api/coding-logs",
		`{"problemUrl":"https://example.test/new","solvedDate":"2026-03-03","memo":"done"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse CodingLogResponse
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created coding log: %v", err)
	}
	created := repository.logs[len(repository.logs)-1]
	if createdResponse.SolvedDate != "2026-03-03" || created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Memo == nil || *created.Memo != "done" {
		t.Fatalf("created coding log = %+v, response = %+v", created, createdResponse)
	}

	updateResponse := performCodingLogRequest(handler, token, http.MethodPut, "/api/coding-logs/1",
		`{"problemUrl":"https://example.test/updated","solvedDate":"2026-03-04","version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.logs[0].UpdatedBy != 42 || repository.logs[0].Version != 1 || repository.logs[0].ProblemURL != "https://example.test/updated" {
		t.Fatalf("updated coding log = %+v", repository.logs[0])
	}

	conflictResponse := performCodingLogRequest(handler, token, http.MethodPut, "/api/coding-logs/1",
		`{"problemUrl":"https://example.test/stale","solvedDate":"2026-03-05","version":0}`)
	if conflictResponse.Code != http.StatusConflict {
		t.Fatalf("version conflict status = %d, want %d", conflictResponse.Code, http.StatusConflict)
	}
	deleteResponse := performCodingLogRequest(handler, token, http.MethodDelete, "/api/coding-logs/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestCodingLogAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/coding-logs")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/coding-logs", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func performCodingLogRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
