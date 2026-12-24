package servicelinks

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

type testRepository struct{ links []ServiceLink }

func (r *testRepository) ListByOwner(_ context.Context, owner int) ([]ServiceLink, error) {
	result := make([]ServiceLink, 0)
	for _, link := range r.links {
		if link.CreatedBy == owner {
			result = append(result, link)
		}
	}
	return result, nil
}
func (r *testRepository) FindByIDAndOwner(_ context.Context, id, owner int) (ServiceLink, error) {
	for _, link := range r.links {
		if link.ID == id && link.CreatedBy == owner {
			return link, nil
		}
	}
	return ServiceLink{}, ErrServiceLinkNotFound
}
func (r *testRepository) Create(_ context.Context, title string, description *string, linkURL string, owner int) (ServiceLink, error) {
	now := time.Now()
	link := ServiceLink{ID: 3, Title: title, Description: description, URL: linkURL, CreatedAt: now, UpdatedAt: now, CreatedBy: owner, UpdatedBy: owner}
	r.links = append(r.links, link)
	return link, nil
}
func (r *testRepository) Update(_ context.Context, id int, title string, description *string, linkURL string, version, owner int) (ServiceLink, error) {
	for i := range r.links {
		link := &r.links[i]
		if link.ID != id || link.CreatedBy != owner {
			continue
		}
		if link.Version != version {
			return ServiceLink{}, ErrVersionConflict
		}
		link.Title = title
		link.Description = description
		link.URL = linkURL
		link.Version++
		link.UpdatedBy = owner
		link.UpdatedAt = time.Now()
		return *link, nil
	}
	return ServiceLink{}, ErrServiceLinkNotFound
}
func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, owner int) error {
	for i, link := range r.links {
		if link.ID == id && link.CreatedBy == owner {
			r.links = append(r.links[:i], r.links[i+1:]...)
			return nil
		}
	}
	return ErrServiceLinkNotFound
}

type principalRepository struct{}

func (principalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestServiceLinkAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	description := "A useful service"
	repository := &testRepository{links: []ServiceLink{{ID: 1, Title: "Owned", Description: &description, URL: "https://example.com", CreatedBy: 42}, {ID: 2, Title: "Other", URL: "https://other.example", CreatedBy: 99}}}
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
	handler := issuer.RequireAuthenticated(principalRepository{}, "/api/service-links")(mux)
	response := performServiceLinkRequest(handler, token, http.MethodGet, "/api/service-links", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []ServiceLinkResponse
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performServiceLinkRequest(handler, token, http.MethodGet, "/api/service-links/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d", response.Code)
	}
	response = performServiceLinkRequest(handler, token, http.MethodPost, "/api/service-links", `{"title":"New","description":"Docs","url":"https://example.org/docs"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	created := repository.links[len(repository.links)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Description == nil || *created.Description != "Docs" {
		t.Fatalf("created service link=%+v", created)
	}
	response = performServiceLinkRequest(handler, token, http.MethodPut, "/api/service-links/1", `{"title":"Updated","url":"https://example.com/new","version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.links[0].Version != 1 || repository.links[0].URL != "https://example.com/new" {
		t.Fatalf("updated service link=%+v", repository.links[0])
	}
	response = performServiceLinkRequest(handler, token, http.MethodDelete, "/api/service-links/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}
func TestServiceLinkAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(principalRepository{}, "/api/service-links")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/service-links", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}
func TestValidateServiceLink(t *testing.T) {
	if err := validateServiceLink("Service", "https://example.com", 1); err != nil {
		t.Fatalf("valid service link rejected: %v", err)
	}
	if err := validateServiceLink(strings.Repeat("x", 101), "https://example.com", 1); err != ErrInvalidServiceLink {
		t.Fatalf("title length error=%v, want %v", err, ErrInvalidServiceLink)
	}
	if err := validateServiceLink("Service", "not-a-url", 1); err != ErrInvalidServiceLink {
		t.Fatalf("URL error=%v, want %v", err, ErrInvalidServiceLink)
	}
}
func performServiceLinkRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
