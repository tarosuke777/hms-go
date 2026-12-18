package tasks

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
	tasks []Task
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int, statusCode, categoryCode *int) ([]Task, error) {
	result := make([]Task, 0)
	for _, task := range r.tasks {
		if task.CreatedBy != ownerID ||
			(statusCode != nil && int(task.Status) != *statusCode) ||
			(categoryCode != nil && int(task.Category) != *categoryCode) {
			continue
		}
		result = append(result, task)
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Task, error) {
	for _, task := range r.tasks {
		if task.ID == id && task.CreatedBy == ownerID {
			return task, nil
		}
	}
	return Task{}, ErrTaskNotFound
}

func (r *testRepository) Create(_ context.Context, task Task, ownerID int) (Task, error) {
	now := time.Now()
	task.ID = len(r.tasks) + 1
	task.CreatedAt = now
	task.UpdatedAt = now
	task.CreatedBy = ownerID
	task.UpdatedBy = ownerID
	r.tasks = append(r.tasks, task)
	return task, nil
}

func (r *testRepository) Update(_ context.Context, task Task, version, ownerID int) (Task, error) {
	for index := range r.tasks {
		current := &r.tasks[index]
		if current.ID != task.ID || current.CreatedBy != ownerID {
			continue
		}
		if current.Version != version {
			return Task{}, ErrVersionConflict
		}
		task.CreatedAt = current.CreatedAt
		task.CreatedBy = current.CreatedBy
		task.UpdatedAt = time.Now()
		task.UpdatedBy = ownerID
		task.Version = current.Version + 1
		*current = task
		return task, nil
	}
	return Task{}, ErrTaskNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, task := range r.tasks {
		if task.ID == id && task.CreatedBy == ownerID {
			r.tasks = append(r.tasks[:index], r.tasks[index+1:]...)
			return nil
		}
	}
	return ErrTaskNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestTaskAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{tasks: []Task{
		{ID: 1, Name: stringPointer("Task one"), Status: StatusTodo, Category: CategoryImmediate, CreatedBy: 42},
		{ID: 2, Name: stringPointer("Backlog task"), Status: StatusCompleted, Category: CategoryBacklog, CreatedBy: 42},
		{ID: 3, Name: stringPointer("Other user's task"), Status: StatusTodo, Category: CategoryImmediate, CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/tasks")(mux)

	listResponse := performTaskRequest(handler, token, http.MethodGet, "/api/tasks", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []TaskResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode task list: %v", err)
	}
	if len(list) != 2 || list[0].ID != 1 || list[1].ID != 2 {
		t.Fatalf("task list = %+v, want tasks owned by user 42", list)
	}

	filteredResponse := performTaskRequest(handler, token, http.MethodGet, "/api/tasks?status=1&category=1", "")
	var filtered []TaskResponse
	if err := json.Unmarshal(filteredResponse.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("decode filtered task list: %v", err)
	}
	if filteredResponse.Code != http.StatusOK || len(filtered) != 1 || filtered[0].ID != 1 {
		t.Fatalf("filtered tasks response = %d %+v, want only task 1", filteredResponse.Code, filtered)
	}
	invalidFilterResponse := performTaskRequest(handler, token, http.MethodGet, "/api/tasks?status=99", "")
	if invalidFilterResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid status filter = %d, want %d", invalidFilterResponse.Code, http.StatusBadRequest)
	}
	invalidCategoryResponse := performTaskRequest(handler, token, http.MethodPost, "/api/tasks",
		`{"status":1,"category":99}`)
	if invalidCategoryResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid category status = %d, want %d", invalidCategoryResponse.Code, http.StatusBadRequest)
	}
	invalidPriorityResponse := performTaskRequest(handler, token, http.MethodPost, "/api/tasks",
		`{"status":1,"category":1,"importance":99}`)
	if invalidPriorityResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid priority status = %d, want %d", invalidPriorityResponse.Code, http.StatusBadRequest)
	}
	foreignResponse := performTaskRequest(handler, token, http.MethodGet, "/api/tasks/3", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign task status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performTaskRequest(handler, token, http.MethodPost, "/api/tasks",
		`{"name":"New task","note":"Do this","status":1,"category":2,"importance":1,"urgency":2}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse TaskResponse
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created task: %v", err)
	}
	created := repository.tasks[len(repository.tasks)-1]
	if createdResponse.Status != 1 || createdResponse.Category != 2 ||
		created.CreatedBy != 42 || created.UpdatedBy != 42 ||
		created.Importance == nil || *created.Importance != PriorityHigh ||
		created.Urgency == nil || *created.Urgency != PriorityLow {
		t.Fatalf("created task = %+v, response = %+v", created, createdResponse)
	}

	updateResponse := performTaskRequest(handler, token, http.MethodPut, "/api/tasks/1",
		`{"name":"Updated task","status":2,"category":1,"version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.tasks[0].UpdatedBy != 42 || repository.tasks[0].Version != 1 ||
		repository.tasks[0].Status != StatusCompleted {
		t.Fatalf("updated task = %+v", repository.tasks[0])
	}

	deleteResponse := performTaskRequest(handler, token, http.MethodDelete, "/api/tasks/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestTaskAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/tasks")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func performTaskRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func stringPointer(value string) *string {
	return &value
}
