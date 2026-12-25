package businesses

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
	items    []Business
	canvases map[int]Canvas
}

func (r *testRepository) List(_ context.Context, owner int) ([]Business, error) {
	out := []Business{}
	for _, b := range r.items {
		if b.CreatedBy == owner {
			out = append(out, b)
		}
	}
	return out, nil
}
func (r *testRepository) Get(_ context.Context, id, owner int) (Business, error) {
	for _, b := range r.items {
		if b.ID == id && b.CreatedBy == owner {
			return b, nil
		}
	}
	return Business{}, ErrNotFound
}
func (r *testRepository) Create(_ context.Context, b Business, owner int) (Business, error) {
	b.ID = 3
	b.CreatedBy = owner
	b.UpdatedBy = owner
	r.items = append(r.items, b)
	return b, nil
}
func (r *testRepository) Update(_ context.Context, b Business, v, owner int) (Business, error) {
	for i := range r.items {
		if r.items[i].ID == b.ID && r.items[i].CreatedBy == owner {
			if r.items[i].Version != v {
				return Business{}, ErrVersionConflict
			}
			b.CreatedBy = owner
			b.UpdatedBy = owner
			b.Version = v + 1
			r.items[i] = b
			return b, nil
		}
	}
	return Business{}, ErrNotFound
}
func (r *testRepository) Delete(_ context.Context, id, owner int) error {
	for i, b := range r.items {
		if b.ID == id && b.CreatedBy == owner {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}
func (r *testRepository) GetCanvas(_ context.Context, id, owner int) (Canvas, error) {
	c, ok := r.canvases[id]
	if !ok {
		return Canvas{}, ErrCanvasNotFound
	}
	if _, e := r.Get(context.Background(), id, owner); e != nil {
		return Canvas{}, ErrCanvasNotFound
	}
	return c, nil
}
func (r *testRepository) SaveCanvas(_ context.Context, c Canvas, v, owner int) (Canvas, error) {
	if _, e := r.Get(context.Background(), c.BusinessID, owner); e != nil {
		return Canvas{}, ErrNotFound
	}
	if c.ID == 0 {
		c.ID = 8
		c.CreatedBy = owner
		r.canvases[c.BusinessID] = c
		return c, nil
	}
	old := r.canvases[c.BusinessID]
	if old.Version != v {
		return Canvas{}, ErrVersionConflict
	}
	c.Version = v + 1
	c.CreatedBy = owner
	r.canvases[c.BusinessID] = c
	return c, nil
}
func (r *testRepository) DeleteCanvas(_ context.Context, id, owner int) error {
	if _, e := r.Get(context.Background(), id, owner); e != nil {
		return ErrCanvasNotFound
	}
	if _, ok := r.canvases[id]; !ok {
		return ErrCanvasNotFound
	}
	delete(r.canvases, id)
	return nil
}

type principalRepo struct{}

func (principalRepo) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestBusinessAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	repo := &testRepository{items: []Business{{ID: 1, Name: "Owned", Genre: string(GenreSaaSService), Status: string(StatusIdea), Overview: "overview", CreatedBy: 42}, {ID: 2, Name: "Foreign", Genre: "OTHER", Status: "OPERATING", CreatedBy: 99}}, canvases: map[int]Canvas{}}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(repo)))
	issuer, e := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	token, e := issuer.GenerateAccessToken("general")
	if e != nil {
		t.Fatal(e)
	}
	handler := issuer.RequireAuthenticated(principalRepo{}, "/api/businesses")(mux)
	resp := perform(handler, token, http.MethodGet, "/api/businesses", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", resp.Code, resp.Body)
	}
	var list []BusinessResponse
	if e = json.Unmarshal(resp.Body.Bytes(), &list); e != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, e)
	}
	resp = perform(handler, token, http.MethodGet, "/api/businesses/2", "")
	if resp.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d", resp.Code)
	}
	resp = perform(handler, token, http.MethodPost, "/api/businesses", `{"name":"New","genre":"SAAS_SERVICE","status":"IDEA","overview":"x"}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", resp.Code, resp.Body)
	}
	for _, body := range []string{
		`{"name":"Invalid genre","genre":"SaaS","status":"IDEA","overview":"x"}`,
		`{"name":"Invalid status","genre":"SAAS_SERVICE","status":"idea","overview":"x"}`,
	} {
		resp = perform(handler, token, http.MethodPost, "/api/businesses", body)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("invalid business enum status=%d body=%s", resp.Code, resp.Body)
		}
	}
	if repo.items[len(repo.items)-1].CreatedBy != 42 {
		t.Fatalf("creator=%d", repo.items[len(repo.items)-1].CreatedBy)
	}
	resp = perform(handler, token, http.MethodPost, "/api/businesses/1/canvas", `{"customerSegments":"teams"}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("canvas create status=%d body=%s", resp.Code, resp.Body)
	}
}
func TestBusinessAPIRequiresAuthentication(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{canvases: map[int]Canvas{}})))
	issuer, e := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	handler := issuer.RequireAuthenticated(principalRepo{}, "/api/businesses")(mux)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/businesses", nil))
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", resp.Code)
	}
}
func perform(h http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	return resp
}
