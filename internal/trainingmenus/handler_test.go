package trainingmenus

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
	menus []TrainingMenu
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]TrainingMenu, error) {
	result := make([]TrainingMenu, 0)
	for _, menu := range r.menus {
		if menu.CreatedBy == ownerID {
			result = append(result, menu)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (TrainingMenu, error) {
	for _, menu := range r.menus {
		if menu.ID == id && menu.CreatedBy == ownerID {
			return menu, nil
		}
	}
	return TrainingMenu{}, ErrMenuNotFound
}

func (r *testRepository) Create(_ context.Context, menu TrainingMenu, ownerID int) (TrainingMenu, error) {
	now := time.Now()
	menu.ID = 3
	menu.CreatedAt = now
	menu.UpdatedAt = now
	menu.CreatedBy = ownerID
	menu.UpdatedBy = ownerID
	r.menus = append(r.menus, menu)
	return menu, nil
}

func (r *testRepository) Update(_ context.Context, menu TrainingMenu, version, ownerID int) (TrainingMenu, error) {
	for index := range r.menus {
		current := &r.menus[index]
		if current.ID != menu.ID || current.CreatedBy != ownerID {
			continue
		}
		if current.Version != version {
			return TrainingMenu{}, ErrVersionConflict
		}
		menu.CreatedAt = current.CreatedAt
		menu.CreatedBy = current.CreatedBy
		menu.UpdatedAt = time.Now()
		menu.UpdatedBy = ownerID
		menu.Version = current.Version + 1
		r.menus[index] = menu
		return menu, nil
	}
	return TrainingMenu{}, ErrMenuNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, menu := range r.menus {
		if menu.ID == id && menu.CreatedBy == ownerID {
			r.menus = append(r.menus[:index], r.menus[index+1:]...)
			return nil
		}
	}
	return ErrMenuNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestTrainingMenuAPIsAndTargetAreaCatalog(t *testing.T) {
	repository := &testRepository{
		menus: []TrainingMenu{
			{ID: 1, Name: "Bench press", TargetAreaID: intPointer(1), CreatedBy: 42, Version: 0},
			{ID: 2, Name: "Other user's menu", TargetAreaID: intPointer(2), CreatedBy: 99, Version: 0},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/training-menus", "/api/target-areas")(mux)

	targetAreasResponse := performRequest(handler, token, http.MethodGet, "/api/target-areas", "")
	if targetAreasResponse.Code != http.StatusOK {
		t.Fatalf("target area status = %d, want %d", targetAreasResponse.Code, http.StatusOK)
	}
	var targetAreas []TargetArea
	if err := json.Unmarshal(targetAreasResponse.Body.Bytes(), &targetAreas); err != nil {
		t.Fatalf("decode target areas: %v", err)
	}
	if len(targetAreas) != 8 || targetAreas[0].ID != 1 || targetAreas[0].Label != "胸" || targetAreas[7].ID != 8 {
		t.Fatalf("target areas = %+v, want the eight TargetArea codes and labels", targetAreas)
	}

	listResponse := performRequest(handler, token, http.MethodGet, "/api/training-menus", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var menus []TrainingMenuResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &menus); err != nil {
		t.Fatalf("decode training menus: %v", err)
	}
	if len(menus) != 1 || menus[0].ID != 1 {
		t.Fatalf("training menus = %+v, want only menu owned by user 42", menus)
	}
	foreignResponse := performRequest(handler, token, http.MethodGet, "/api/training-menus/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign menu status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performRequest(handler, token, http.MethodPost, "/api/training-menus",
		`{"name":"Squat","targetAreaId":8,"maxWeight":100,"maxReps":12,"maxSets":4}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	created := repository.menus[len(repository.menus)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.TargetAreaID == nil || *created.TargetAreaID != 8 {
		t.Fatalf("created training menu = %+v; want owner 42 and target area 8", created)
	}

	updateResponse := performRequest(handler, token, http.MethodPut, "/api/training-menus/1",
		`{"name":"Updated bench press","targetAreaId":1,"version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.menus[0].UpdatedBy != 42 || repository.menus[0].Version != 1 {
		t.Fatalf("updated menu = %+v; want updater 42 and version 1", repository.menus[0])
	}

	invalidAreaResponse := performRequest(handler, token, http.MethodPost, "/api/training-menus",
		`{"name":"Invalid","targetAreaId":99}`)
	if invalidAreaResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid target area status = %d, want %d", invalidAreaResponse.Code, http.StatusBadRequest)
	}

	deleteResponse := performRequest(handler, token, http.MethodDelete, "/api/training-menus/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestTrainingMenuAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/training-menus", "/api/target-areas")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/training-menus", nil))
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
