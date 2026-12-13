package music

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
	items []Music
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int, artistID *int) ([]Music, error) {
	items := make([]Music, 0)
	for _, item := range r.items {
		if item.CreatedBy != ownerID {
			continue
		}
		if artistID != nil && (item.ArtistID == nil || *item.ArtistID != *artistID) {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Music, error) {
	for _, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			return item, nil
		}
	}
	return Music{}, ErrMusicNotFound
}

func (r *testRepository) Create(_ context.Context, name string, artistID *int, link string, ownerID int) (Music, error) {
	now := time.Now()
	item := Music{ID: 3, Name: name, ArtistID: artistID, CreatedBy: ownerID, UpdatedBy: ownerID, CreatedAt: now, UpdatedAt: now}
	if link != "" {
		item.Link = &link
	}
	r.items = append(r.items, item)
	return item, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, artistID *int, link string, version, ownerID int) (Music, error) {
	for index := range r.items {
		item := &r.items[index]
		if item.ID != id || item.CreatedBy != ownerID {
			continue
		}
		if item.Version != version {
			return Music{}, ErrVersionConflict
		}
		item.Name = name
		if artistID != nil {
			item.ArtistID = artistID
		}
		item.Link = nil
		if link != "" {
			item.Link = &link
		}
		item.UpdatedBy = ownerID
		item.UpdatedAt = time.Now()
		item.Version++
		return *item, nil
	}
	return Music{}, ErrMusicNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			r.items = append(r.items[:index], r.items[index+1:]...)
			return nil
		}
	}
	return ErrMusicNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestMusicAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	artistID := 5
	repository := &testRepository{
		items: []Music{
			{ID: 1, Name: "Owned song", ArtistID: intPointer(4), CreatedBy: 42, Version: 0},
			{ID: 2, Name: "Other user's song", ArtistID: intPointer(4), CreatedBy: 99, Version: 0},
			{ID: 3, Name: "Another owned song", ArtistID: intPointer(5), CreatedBy: 42, Version: 0},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/music")(mux)

	listResponse := performRequest(handler, token, http.MethodGet, "/api/music", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []MusicResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode music list: %v", err)
	}
	if len(list) != 2 || list[0].ID != 1 || list[1].ID != 3 {
		t.Fatalf("music list = %+v, want both songs owned by user 42", list)
	}
	filteredListResponse := performRequest(handler, token, http.MethodGet, "/api/music?artistId=4", "")
	if filteredListResponse.Code != http.StatusOK {
		t.Fatalf("filtered list status = %d, want %d; body=%s", filteredListResponse.Code, http.StatusOK, filteredListResponse.Body)
	}
	var filteredList []MusicResponse
	if err := json.Unmarshal(filteredListResponse.Body.Bytes(), &filteredList); err != nil {
		t.Fatalf("decode filtered music list: %v", err)
	}
	if len(filteredList) != 1 || filteredList[0].ID != 1 {
		t.Fatalf("filtered music list = %+v, want only owned music associated with artist 4", filteredList)
	}
	invalidFilterResponse := performRequest(handler, token, http.MethodGet, "/api/music?artistId=0", "")
	if invalidFilterResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid filter status = %d, want %d", invalidFilterResponse.Code, http.StatusBadRequest)
	}

	getResponse := performRequest(handler, token, http.MethodGet, "/api/music/1", "")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d; body=%s", getResponse.Code, http.StatusOK, getResponse.Body)
	}
	foreignResponse := performRequest(handler, token, http.MethodGet, "/api/music/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign music status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performRequest(handler, token, http.MethodPost, "/api/music",
		`{"name":"New song","artistId":5,"link":"https://example.test/song"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	created := repository.items[len(repository.items)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.ArtistID == nil || *created.ArtistID != artistID {
		t.Fatalf("created music = %+v; want audit user 42 and artist ID 5", created)
	}

	updateResponse := performRequest(handler, token, http.MethodPut, "/api/music/1",
		`{"name":"Updated song","artistId":5,"link":"https://example.test/updated","version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.items[0].UpdatedBy != 42 || repository.items[0].Version != 1 {
		t.Fatalf("updated music = %+v; want updater 42 and version 1", repository.items[0])
	}

	omittedArtistResponse := performRequest(handler, token, http.MethodPut, "/api/music/1",
		`{"name":"Renamed again","version":1}`)
	if omittedArtistResponse.Code != http.StatusOK {
		t.Fatalf("update without artist status = %d, want %d; body=%s", omittedArtistResponse.Code, http.StatusOK, omittedArtistResponse.Body)
	}
	if repository.items[0].ArtistID == nil || *repository.items[0].ArtistID != artistID {
		t.Fatalf("artist ID after update omission = %v, want %d", repository.items[0].ArtistID, artistID)
	}

	deleteResponse := performRequest(handler, token, http.MethodDelete, "/api/music/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestMusicAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/music")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/music", nil))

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
