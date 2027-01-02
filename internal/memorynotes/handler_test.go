package memorynotes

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

type handlerTestRepository struct{ notes []MemoryNote }

func (r *handlerTestRepository) List(_ context.Context, owner int, kind string) ([]MemoryNote, error) {
	result := []MemoryNote{}
	for _, note := range r.notes {
		if note.CreatedBy == owner && (kind == "" || note.Kind == kind) {
			result = append(result, note)
		}
	}
	return result, nil
}

func (r *handlerTestRepository) Get(_ context.Context, id, owner int) (MemoryNote, error) {
	for _, note := range r.notes {
		if note.ID == id && note.CreatedBy == owner {
			return note, nil
		}
	}
	return MemoryNote{}, ErrNotFound
}

func (r *handlerTestRepository) Save(_ context.Context, note MemoryNote, owner int) (MemoryNote, error) {
	if note.ID == 0 {
		note.ID, note.CreatedBy, note.UpdatedBy = len(r.notes)+1, owner, owner
		note.CreatedAt, note.UpdatedAt = time.Now(), time.Now()
		r.notes = append(r.notes, note)
		return note, nil
	}
	for i := range r.notes {
		current := &r.notes[i]
		if current.ID != note.ID || current.CreatedBy != owner {
			continue
		}
		if current.Version != note.Version {
			return MemoryNote{}, ErrConflict
		}
		note.CreatedBy, note.CreatedAt = current.CreatedBy, current.CreatedAt
		note.UpdatedBy, note.UpdatedAt, note.Version = owner, time.Now(), current.Version+1
		*current = note
		return note, nil
	}
	return MemoryNote{}, ErrNotFound
}

func (r *handlerTestRepository) Delete(_ context.Context, id, owner int) error {
	for i, note := range r.notes {
		if note.ID == id && note.CreatedBy == owner {
			r.notes = append(r.notes[:i], r.notes[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestMemoryNoteAPIsAreAuthenticatedAndOwnerScoped(t *testing.T) {
	cue := "rainy evening"
	repository := &handlerTestRepository{notes: []MemoryNote{
		{ID: 1, Kind: "RECALL", Title: "Station platform", Cue: &cue, Body: "Smell of wet concrete", CreatedBy: 42},
		{ID: 2, Kind: "IMAGINE", Title: "Other user's note", Body: "Hidden", CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/memory-notes")(mux)

	response := performMemoryNoteRequest(handler, token, http.MethodGet, "/api/memory-notes", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body)
	}
	var list []MemoryNote
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodGet, "/api/memory-notes?kind=IMAGINE", "")
	if response.Code != http.StatusOK {
		t.Fatalf("filtered list status=%d body=%s", response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list) != 0 {
		t.Fatalf("filtered list=%+v err=%v", list, err)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodGet, "/api/memory-notes?kind=UNKNOWN", "")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid kind filter status=%d body=%s", response.Code, response.Body)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodGet, "/api/memory-notes/2", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign get status=%d body=%s", response.Code, response.Body)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodPost, "/api/memory-notes", `{"kind":"IMAGINE","title":"Morning cafe","cue":"espresso","body":"Sitting by the window"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body)
	}
	if created := repository.notes[len(repository.notes)-1]; created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Kind != "IMAGINE" {
		t.Fatalf("created memory note=%+v", created)
	}
	for _, kind := range []string{"RECALL", "IMAGINE"} {
		response = performMemoryNoteRequest(handler, token, http.MethodPost, "/api/memory-notes", `{"kind":"`+kind+`","title":"Title-`+kind+`","body":"Body"}`)
		if response.Code != http.StatusCreated {
			t.Errorf("create with kind %q status=%d body=%s", kind, response.Code, response.Body)
		}
	}
	count := len(repository.notes)
	response = performMemoryNoteRequest(handler, token, http.MethodPost, "/api/memory-notes", `{"kind":"UNKNOWN","title":"Invalid","body":"Body"}`)
	if response.Code != http.StatusUnprocessableEntity || len(repository.notes) != count {
		t.Fatalf("invalid kind status=%d notes=%d want status=422 notes=%d", response.Code, len(repository.notes), count)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodPost, "/api/memory-notes", `{"kind":"RECALL","title":"   ","body":"Body"}`)
	if response.Code != http.StatusBadRequest || len(repository.notes) != count {
		t.Fatalf("blank title status=%d notes=%d want status=400 notes=%d", response.Code, len(repository.notes), count)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodPost, "/api/memory-notes", `{"kind":"RECALL","title":"Title","body":"   "}`)
	if response.Code != http.StatusBadRequest || len(repository.notes) != count {
		t.Fatalf("blank body status=%d notes=%d want status=400 notes=%d", response.Code, len(repository.notes), count)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodPut, "/api/memory-notes/1", `{"kind":"IMAGINE","title":"Updated","cue":"revised cue","body":"Updated body","version":0}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body)
	}
	if repository.notes[0].Version != 1 || repository.notes[0].Title != "Updated" || repository.notes[0].Kind != "IMAGINE" {
		t.Fatalf("updated memory note=%+v", repository.notes[0])
	}
	response = performMemoryNoteRequest(handler, token, http.MethodPut, "/api/memory-notes/1", `{"kind":"RECALL","title":"Stale","body":"Stale body","version":0}`)
	if response.Code != http.StatusConflict {
		t.Fatalf("stale update status=%d body=%s want 409", response.Code, response.Body)
	}
	response = performMemoryNoteRequest(handler, token, http.MethodDelete, "/api/memory-notes/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body)
	}
}

func TestMemoryNoteAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&handlerTestRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/memory-notes")(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/memory-notes", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", response.Code)
	}
}

func performMemoryNoteRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
