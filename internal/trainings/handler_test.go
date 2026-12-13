package trainings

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
	trainings []Training
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]Training, error) {
	result := make([]Training, 0)
	for _, training := range r.trainings {
		if training.CreatedBy == ownerID {
			result = append(result, training)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Training, error) {
	for _, training := range r.trainings {
		if training.ID == id && training.CreatedBy == ownerID {
			return training, nil
		}
	}
	return Training{}, ErrTrainingNotFound
}

func (r *testRepository) Create(_ context.Context, training Training, ownerID int) (Training, error) {
	now := time.Now()
	training.ID = 3
	training.CreatedAt = now
	training.UpdatedAt = now
	training.CreatedBy = ownerID
	training.UpdatedBy = ownerID
	if training.TrainingMenuID != nil && *training.TrainingMenuID == 9 {
		training.TrainingAreaID = intPointer(1)
	}
	r.trainings = append(r.trainings, training)
	return training, nil
}

func (r *testRepository) Update(_ context.Context, training Training, version, ownerID int) (Training, error) {
	for index := range r.trainings {
		current := &r.trainings[index]
		if current.ID != training.ID || current.CreatedBy != ownerID {
			continue
		}
		if current.Version != version {
			return Training{}, ErrVersionConflict
		}
		training.CreatedAt = current.CreatedAt
		training.CreatedBy = current.CreatedBy
		training.UpdatedAt = time.Now()
		training.UpdatedBy = ownerID
		training.Version = current.Version + 1
		if training.TrainingMenuID != nil && *training.TrainingMenuID == 9 {
			training.TrainingAreaID = intPointer(1)
		}
		r.trainings[index] = training
		return training, nil
	}
	return Training{}, ErrTrainingNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, training := range r.trainings {
		if training.ID == id && training.CreatedBy == ownerID {
			r.trainings = append(r.trainings[:index], r.trainings[index+1:]...)
			return nil
		}
	}
	return ErrTrainingNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestTrainingAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{
		trainings: []Training{
			{ID: 1, TrainingDate: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), TrainingMenuID: intPointer(9), TrainingAreaID: intPointer(1), CreatedBy: 42, Version: 0},
			{ID: 2, TrainingDate: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), CreatedBy: 99, Version: 0},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/trainings")(mux)

	listResponse := performRequest(handler, token, http.MethodGet, "/api/trainings", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []TrainingResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode trainings: %v", err)
	}
	if len(list) != 1 || list[0].TrainingID != 1 || list[0].TrainingAreaID == nil || *list[0].TrainingAreaID != 1 {
		t.Fatalf("training list = %+v; want owned training with derived area code 1", list)
	}
	foreignResponse := performRequest(handler, token, http.MethodGet, "/api/trainings/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign training status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performRequest(handler, token, http.MethodPost, "/api/trainings",
		`{"trainingDate":"2026-12-13","trainingMenuId":9,"weight":80,"reps":8,"sets":3}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse TrainingResponse
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created training: %v", err)
	}
	if createdResponse.TrainingDate != "2026-12-13" || createdResponse.TrainingAreaID == nil || *createdResponse.TrainingAreaID != 1 {
		t.Fatalf("created response = %+v; want date and derived area", createdResponse)
	}
	created := repository.trainings[len(repository.trainings)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 {
		t.Fatalf("created audit IDs = %d/%d; want 42/42", created.CreatedBy, created.UpdatedBy)
	}

	updateResponse := performRequest(handler, token, http.MethodPut, "/api/trainings/1",
		`{"trainingDate":"2026-12-14","trainingMenuId":9,"weight":85,"reps":6,"sets":4,"version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.trainings[0].Version != 1 || repository.trainings[0].UpdatedBy != 42 {
		t.Fatalf("updated training = %+v; want version 1 and updater 42", repository.trainings[0])
	}

	invalidDateResponse := performRequest(handler, token, http.MethodPost, "/api/trainings",
		`{"trainingDate":"not-a-date"}`)
	if invalidDateResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status = %d, want %d", invalidDateResponse.Code, http.StatusBadRequest)
	}

	deleteResponse := performRequest(handler, token, http.MethodDelete, "/api/trainings/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestTrainingAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/trainings")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/trainings", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func performRequest(handler http.Handler, token string, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func intPointer(value int) *int {
	return &value
}
