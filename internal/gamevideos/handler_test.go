package gamevideos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"hms/internal/auth"
)

type testRepository struct {
	items []GameVideo
}

func (r *testRepository) List(_ context.Context, title, name *string, offset int64, limit int) ([]GameVideo, int64, error) {
	filtered := make([]GameVideo, 0)
	for _, item := range r.items {
		if title != nil && item.Title != *title {
			continue
		}
		if name != nil && (item.Name == nil || *item.Name != *name) {
			continue
		}
		filtered = append(filtered, item)
	}
	total := int64(len(filtered))
	if offset >= total {
		return []GameVideo{}, total, nil
	}
	end := offset + int64(limit)
	if end > total {
		end = total
	}
	return filtered[offset:end], total, nil
}

func (r *testRepository) ListTitles(context.Context) ([]string, error) {
	return []string{"Action", "RPG"}, nil
}

func (r *testRepository) ListNames(_ context.Context, title *string) ([]string, error) {
	if title != nil && *title == "Action" {
		return []string{"Episode One"}, nil
	}
	return []string{"Boss", "Episode One"}, nil
}

func (r *testRepository) ListAllByTitleAndID(context.Context) ([]GameVideo, error) {
	return r.items, nil
}

func (r *testRepository) FindByID(_ context.Context, id int64) (GameVideo, error) {
	for _, item := range r.items {
		if item.ID == id {
			return item, nil
		}
	}
	return GameVideo{}, ErrGameVideoNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestGameVideoAPIIncludesGeneratedVideoURLAndServiceEndpoints(t *testing.T) {
	createdAt := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	name := "Episode One"
	repository := &testRepository{items: []GameVideo{
		{ID: 1, Title: "Action", Name: &name, FileName: "ep 1#日本.mp4", CreatedAt: &createdAt},
		{ID: 2, Title: "Action", FileName: "episode-2.mp4"},
		{ID: 3, Title: "RPG", Name: stringPointer("Boss"), FileName: "boss.mp4"},
	}}
	service, err := NewService(repository, Config{
		FileServerBaseURL: "https://files.example.test/archive/",
		VideosPath:        "videos/",
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(service))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.GenerateAccessToken("general")
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/game-videos")(mux)

	listResponse := performGameVideoRequest(handler, token, http.MethodGet,
		"/api/game-videos?title=%20Action%20&page=0&size=1")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var page Page
	if err := json.Unmarshal(listResponse.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode game video page: %v", err)
	}
	if page.Number != 0 || page.Size != 1 || page.TotalElements != 2 || page.TotalPages != 2 ||
		page.NumberOfElements != 1 || page.Empty || !page.First || page.Last ||
		len(page.Content) != 1 || page.Content[0].ID != 1 {
		t.Fatalf("page = %+v; unexpected pagination result", page)
	}
	if page.Content[0].VideoURL != "https://files.example.test/archive/videos/ep%201%23%E6%97%A5%E6%9C%AC.mp4" {
		t.Fatalf("videoUrl = %q; path segments should be escaped", page.Content[0].VideoURL)
	}

	allResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos")
	if allResponse.Code != http.StatusOK {
		t.Fatalf("default list status = %d, want %d; body=%s", allResponse.Code, http.StatusOK, allResponse.Body)
	}
	if err := json.Unmarshal(allResponse.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode default game video page: %v", err)
	}
	if page.Size != 10 || page.TotalElements != 3 {
		t.Fatalf("default page = %+v; want size 10 and all videos", page)
	}

	titlesResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/titles")
	var titles []string
	if err := json.Unmarshal(titlesResponse.Body.Bytes(), &titles); err != nil {
		t.Fatalf("decode game video titles: %v", err)
	}
	if titlesResponse.Code != http.StatusOK || !reflect.DeepEqual(titles, []string{"Action", "RPG"}) {
		t.Fatalf("titles = status %d, %v; want sorted distinct titles", titlesResponse.Code, titles)
	}

	namesResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/names?title=Action")
	var names []string
	if err := json.Unmarshal(namesResponse.Body.Bytes(), &names); err != nil {
		t.Fatalf("decode game video names: %v", err)
	}
	if namesResponse.Code != http.StatusOK || !reflect.DeepEqual(names, []string{"Episode One"}) {
		t.Fatalf("names = status %d, %v; want names filtered by title", namesResponse.Code, names)
	}

	mapResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/map")
	var titleMap map[string]string
	if err := json.Unmarshal(mapResponse.Body.Bytes(), &titleMap); err != nil {
		t.Fatalf("decode game video map: %v", err)
	}
	if titleMap["1"] != "Action" || titleMap["3"] != "RPG" {
		t.Fatalf("title map = %v; want ID-to-title values", titleMap)
	}

	targetMapResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/target-map")
	var targetMap map[string]string
	if err := json.Unmarshal(targetMapResponse.Body.Bytes(), &targetMap); err != nil {
		t.Fatalf("decode game video target map: %v", err)
	}
	if targetMap["1"] != "Action / Episode One / 2024/01/02" ||
		targetMap["2"] != "Action / - / -" {
		t.Fatalf("target map = %v; unexpected target labels", targetMap)
	}

	getResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/3")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d; body=%s", getResponse.Code, http.StatusOK, getResponse.Body)
	}
	var form Form
	if err := json.Unmarshal(getResponse.Body.Bytes(), &form); err != nil {
		t.Fatalf("decode game video: %v", err)
	}
	if form.ID != 3 || form.VideoURL != "https://files.example.test/archive/videos/boss.mp4" {
		t.Fatalf("game video = %+v; unexpected details", form)
	}

	notFoundResponse := performGameVideoRequest(handler, token, http.MethodGet, "/api/game-videos/999")
	if notFoundResponse.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d, want %d", notFoundResponse.Code, http.StatusNotFound)
	}
}

func TestGameVideoAPIRequiresAuthentication(t *testing.T) {
	service, err := NewService(&testRepository{}, Config{
		FileServerBaseURL: DefaultFileServerBaseURL,
		VideosPath:        DefaultVideosPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(service))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/game-videos")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/game-videos", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestGameVideoServiceRejectsInvalidConfig(t *testing.T) {
	_, err := NewService(&testRepository{}, Config{
		FileServerBaseURL: "not-an-absolute-url",
		VideosPath:        DefaultVideosPath,
	})
	if err == nil {
		t.Fatal("NewService accepted an invalid file server URL")
	}
}

func performGameVideoRequest(handler http.Handler, token, method, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(""))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func stringPointer(value string) *string {
	return &value
}
