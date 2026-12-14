package movies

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
	items []Movie
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int, castID, genreCode *int, isAdult *bool) ([]Movie, error) {
	result := make([]Movie, 0)
	for _, item := range r.items {
		if item.CreatedBy != ownerID ||
			(castID != nil && (item.CastID == nil || *item.CastID != *castID)) ||
			(genreCode != nil && int(item.Genre) != *genreCode) ||
			(isAdult != nil && item.IsAdult != *isAdult) {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Movie, error) {
	for _, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			return item, nil
		}
	}
	return Movie{}, ErrMovieNotFound
}

func (r *testRepository) Create(_ context.Context, name string, castID *int, link, note *string, genreCode int, isAdult bool, ownerID int) (Movie, error) {
	if castID != nil && *castID == 777 {
		return Movie{}, ErrCastNotFound
	}
	now := time.Now()
	item := Movie{
		ID: 4, Name: name, CastID: castID, Link: link, Note: note,
		Genre: Genre(genreCode), IsAdult: isAdult, CreatedAt: now, UpdatedAt: now,
		CreatedBy: ownerID, UpdatedBy: ownerID,
	}
	r.items = append(r.items, item)
	return item, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, castID *int, link, note *string, genreCode int, isAdult bool, version, ownerID int) (Movie, error) {
	for i := range r.items {
		item := &r.items[i]
		if item.ID != id || item.CreatedBy != ownerID {
			continue
		}
		if item.Version != version {
			return Movie{}, ErrVersionConflict
		}
		item.Name, item.CastID, item.Link, item.Note = name, castID, link, note
		item.Genre, item.IsAdult, item.UpdatedBy = Genre(genreCode), isAdult, ownerID
		item.UpdatedAt = time.Now()
		item.Version++
		return *item, nil
	}
	return Movie{}, ErrMovieNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for i, item := range r.items {
		if item.ID == id && item.CreatedBy == ownerID {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return ErrMovieNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestMovieAPIsAreAuthenticatedFilteredAndScoped(t *testing.T) {
	castID := 8
	repository := &testRepository{items: []Movie{
		{ID: 1, Name: "Live action", CastID: &castID, Genre: GenreReal, CreatedBy: 42},
		{ID: 2, Name: "Adult anime", Genre: GenreAnime, IsAdult: true, CreatedBy: 42},
		{ID: 3, Name: "Other user's movie", Genre: GenreReal, CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/movies")(mux)

	listResponse := performMovieRequest(handler, token, http.MethodGet, "/api/movies", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []MovieResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode movie list: %v", err)
	}
	if len(list) != 2 || list[0].ID != 1 || list[1].ID != 2 {
		t.Fatalf("movie list = %+v, want only movies owned by user 42", list)
	}

	filteredResponse := performMovieRequest(handler, token, http.MethodGet, "/api/movies?castId=8&genre=1&isAdult=false", "")
	var filtered []MovieResponse
	if err := json.Unmarshal(filteredResponse.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("decode filtered movie list: %v", err)
	}
	if filteredResponse.Code != http.StatusOK || len(filtered) != 1 || filtered[0].ID != 1 {
		t.Fatalf("filtered response = status %d, items %+v; want movie 1", filteredResponse.Code, filtered)
	}

	invalidFilterResponse := performMovieRequest(handler, token, http.MethodGet, "/api/movies?genre=3", "")
	if invalidFilterResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid genre status = %d, want %d", invalidFilterResponse.Code, http.StatusBadRequest)
	}
	foreignResponse := performMovieRequest(handler, token, http.MethodGet, "/api/movies/3", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign movie status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performMovieRequest(handler, token, http.MethodPost, "/api/movies",
		`{"name":"New movie","castId":8,"genre":2,"note":"Example note"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse MovieResponse
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created movie: %v", err)
	}
	created := repository.items[len(repository.items)-1]
	if createdResponse.Genre != 2 || created.CreatedBy != 42 || created.UpdatedBy != 42 ||
		created.Genre != GenreAnime || created.CastID == nil || *created.CastID != 8 {
		t.Fatalf("created movie = %+v; want anime with cast 8 and audit IDs 42", created)
	}

	foreignCastResponse := performMovieRequest(handler, token, http.MethodPost, "/api/movies",
		`{"name":"Invalid association","castId":777,"genre":1}`)
	if foreignCastResponse.Code != http.StatusBadRequest {
		t.Fatalf("foreign cast status = %d, want %d", foreignCastResponse.Code, http.StatusBadRequest)
	}

	updateResponse := performMovieRequest(handler, token, http.MethodPut, "/api/movies/1",
		`{"name":"Updated movie","genre":99,"isAdult":true,"version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.items[0].UpdatedBy != 42 || repository.items[0].Version != 1 || repository.items[0].Genre != GenreOther {
		t.Fatalf("updated movie = %+v; want updater 42, version 1, and OTHER genre", repository.items[0])
	}

	deleteResponse := performMovieRequest(handler, token, http.MethodDelete, "/api/movies/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestMovieGenreAPIListsCodesAndLabels(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterGenreRoutes(api)
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.GenerateAccessToken("general")
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/movie-genres")(mux)
	response := performMovieRequest(handler, token, http.MethodGet, "/api/movie-genres", "")
	if response.Code != http.StatusOK {
		t.Fatalf("genre list status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body)
	}
	var genres []GenreResponse
	if err := json.Unmarshal(response.Body.Bytes(), &genres); err != nil {
		t.Fatalf("decode movie genres: %v", err)
	}
	if len(genres) != 3 || genres[0] != (GenreResponse{Code: 1, Label: "実写"}) ||
		genres[1] != (GenreResponse{Code: 2, Label: "アニメ"}) ||
		genres[2] != (GenreResponse{Code: 99, Label: "その他"}) {
		t.Fatalf("genres = %+v; want codes and labels from MovieGenre", genres)
	}
}

func performMovieRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
