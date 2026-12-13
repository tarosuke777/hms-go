package artists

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
	artists []Artist
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]Artist, error) {
	result := make([]Artist, 0)
	for _, artist := range r.artists {
		if artist.CreatedBy == ownerID {
			result = append(result, artist)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Artist, error) {
	for _, artist := range r.artists {
		if artist.ID == id && artist.CreatedBy == ownerID {
			return artist, nil
		}
	}
	return Artist{}, ErrArtistNotFound
}

func (r *testRepository) Create(_ context.Context, name string, ownerID int) (Artist, error) {
	artist := Artist{
		ID:        3,
		Name:      name,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		CreatedBy: ownerID,
		UpdatedBy: ownerID,
	}
	r.artists = append(r.artists, artist)
	return artist, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, version, ownerID int) (Artist, error) {
	for index := range r.artists {
		artist := &r.artists[index]
		if artist.ID != id || artist.CreatedBy != ownerID {
			continue
		}
		if artist.Version != version {
			return Artist{}, ErrVersionConflict
		}
		artist.Name = name
		artist.UpdatedBy = ownerID
		artist.UpdatedAt = time.Now()
		artist.Version++
		return *artist, nil
	}
	return Artist{}, ErrArtistNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, artist := range r.artists {
		if artist.ID == id && artist.CreatedBy == ownerID {
			r.artists = append(r.artists[:index], r.artists[index+1:]...)
			return nil
		}
	}
	return ErrArtistNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestArtistAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &testRepository{
		artists: []Artist{
			{ID: 1, Name: "Owned", CreatedBy: 42, Version: 0},
			{ID: 2, Name: "Other user's", CreatedBy: 99, Version: 0},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/artists")(mux)

	listRequest := httptest.NewRequest(http.MethodGet, "/api/artists", nil)
	listRequest.Header.Set("Authorization", "Bearer "+token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []ArtistResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode artist list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("artist list = %+v, want only artist owned by user 42", list)
	}

	detailRequest := httptest.NewRequest(http.MethodGet, "/api/artists/1", nil)
	detailRequest.Header.Set("Authorization", "Bearer "+token)
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, detailRequest)
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want %d; body=%s", detailResponse.Code, http.StatusOK, detailResponse.Body)
	}

	foreignRequest := httptest.NewRequest(http.MethodGet, "/api/artists/2", nil)
	foreignRequest.Header.Set("Authorization", "Bearer "+token)
	foreignResponse := httptest.NewRecorder()
	handler.ServeHTTP(foreignResponse, foreignRequest)
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign artist status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createRequest := httptest.NewRequest(http.MethodPost, "/api/artists", strings.NewReader(`{"name":"New artist"}`))
	createRequest.Header.Set("Authorization", "Bearer "+token)
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	if got := repository.artists[len(repository.artists)-1].CreatedBy; got != 42 {
		t.Fatalf("created_by = %d, want authenticated user ID 42", got)
	}

	updateRequest := httptest.NewRequest(http.MethodPut, "/api/artists/1", strings.NewReader(`{"name":"Updated","version":0}`))
	updateRequest.Header.Set("Authorization", "Bearer "+token)
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if got := repository.artists[0].UpdatedBy; got != 42 {
		t.Fatalf("updated_by = %d, want authenticated user ID 42", got)
	}

	foreignDeleteRequest := httptest.NewRequest(http.MethodDelete, "/api/artists/2", nil)
	foreignDeleteRequest.Header.Set("Authorization", "Bearer "+token)
	foreignDeleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(foreignDeleteResponse, foreignDeleteRequest)
	if foreignDeleteResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign delete status = %d, want %d", foreignDeleteResponse.Code, http.StatusNotFound)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/artists/1", nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+token)
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestArtistAPIsRejectMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/artists")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/artists", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
