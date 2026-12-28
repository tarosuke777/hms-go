package images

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

type testRepository struct{ items []Image }

func (r *testRepository) ListByOwner(_ context.Context, ownerID int, genre *string) ([]Image, error) {
	result := make([]Image, 0)
	for _, item := range r.items {
		if item.CreatedBy == ownerID && (genre == nil || item.Genre != nil && *item.Genre == *genre) {
			result = append(result, item)
		}
	}
	return result, nil
}
func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Image, error) {
	for _, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			return item, nil
		}
	}
	return Image{}, ErrImageNotFound
}
func (r *testRepository) Create(_ context.Context, fileName string, genre, name *string, ownerID int) (Image, error) {
	now := time.Now()
	item := Image{ID: 4, Genre: genre, Name: name, FileName: fileName, CreatedAt: now, UpdatedAt: now, CreatedBy: ownerID, UpdatedBy: ownerID}
	r.items = append(r.items, item)
	return item, nil
}
func (r *testRepository) Update(_ context.Context, id int, genre, name *string, version, ownerID int) (Image, error) {
	for index := range r.items {
		item := &r.items[index]
		if item.ID != id || item.CreatedBy != ownerID {
			continue
		}
		if item.Version != version {
			return Image{}, ErrVersionConflict
		}
		item.Genre, item.Name, item.UpdatedBy, item.Version, item.UpdatedAt = genre, name, ownerID, item.Version+1, time.Now()
		return *item, nil
	}
	return Image{}, ErrImageNotFound
}
func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			r.items = append(r.items[:index], r.items[index+1:]...)
			return nil
		}
	}
	return ErrImageNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestImageAPIsAreAuthenticatedScopedAndUpdateOnlyMetadata(t *testing.T) {
	photo, illust := "photo", "illust"
	repository := &testRepository{items: []Image{{ID: 1, Genre: &photo, FileName: "photo.jpg", CreatedBy: 42}, {ID: 2, Genre: &illust, FileName: "drawing.png", CreatedBy: 42}, {ID: 3, Genre: &illust, FileName: "other.png", CreatedBy: 99}}}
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/images")(mux)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	listResponse := request(http.MethodGet, "/api/images", "")
	var listed []ImageResponse
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d; body=%s", listResponse.Code, listResponse.Body)
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != 1 || listed[1].ID != 2 {
		t.Fatalf("list = %+v, want both owned images", listed)
	}
	if response := request(http.MethodGet, "/api/images?genre=illust", ""); response.Code != http.StatusOK {
		t.Fatalf("filtered list status = %d; body=%s", response.Code, response.Body)
	} else {
		var filtered []ImageResponse
		if err := json.Unmarshal(response.Body.Bytes(), &filtered); err != nil {
			t.Fatal(err)
		}
		if len(filtered) != 1 || filtered[0].ID != 2 {
			t.Fatalf("filtered list = %+v, want owned illust 2", filtered)
		}
	}
	if response := request(http.MethodGet, "/api/images?genre=video", ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid filter status = %d, want 400; body=%s", response.Code, response.Body)
	}
	if response := request(http.MethodGet, "/api/images/3", ""); response.Code != http.StatusNotFound {
		t.Fatalf("foreign image status = %d, want 404", response.Code)
	}
	if response := request(http.MethodPost, "/api/images", `{"genre":"photo","name":"Portrait","fileName":"portrait.jpg"}`); response.Code != http.StatusCreated {
		t.Fatalf("create status = %d; body=%s", response.Code, response.Body)
	}
	created := repository.items[len(repository.items)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.FileName != "portrait.jpg" {
		t.Fatalf("created image = %+v", created)
	}
	if response := request(http.MethodPost, "/api/images", `{"genre":"video","fileName":"x.jpg"}`); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid genre status = %d, want 400; body=%s", response.Code, response.Body)
	}
	if response := request(http.MethodPut, "/api/images/1", `{"genre":"illust","name":"Updated","version":0}`); response.Code != http.StatusOK {
		t.Fatalf("update status = %d; body=%s", response.Code, response.Body)
	}
	updated := repository.items[0]
	if updated.Genre == nil || *updated.Genre != "illust" || updated.Name == nil || *updated.Name != "Updated" || updated.FileName != "photo.jpg" || updated.Version != 1 || updated.UpdatedBy != 42 {
		t.Fatalf("updated image = %+v", updated)
	}
	if response := request(http.MethodDelete, "/api/images/1", ""); response.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", response.Code)
	}
}
