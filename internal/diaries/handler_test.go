package diaries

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

type handlerTestRepository struct{ diaries []Diary }

func (r *handlerTestRepository) ListByOwner(_ context.Context, ownerID int) ([]Diary, error) {
	result := make([]Diary, 0)
	for _, diary := range r.diaries {
		if diary.CreatedBy == ownerID {
			result = append(result, diary)
		}
	}
	return result, nil
}
func (r *handlerTestRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Diary, error) {
	for _, diary := range r.diaries {
		if diary.ID == id && diary.CreatedBy == ownerID {
			return diary, nil
		}
	}
	return Diary{}, ErrDiaryNotFound
}
func (r *handlerTestRepository) Create(_ context.Context, diary Diary, ownerID int) (Diary, error) {
	now := time.Now()
	diary.ID = len(r.diaries) + 1
	diary.CreatedAt, diary.UpdatedAt = now, now
	diary.CreatedBy, diary.UpdatedBy = ownerID, ownerID
	r.diaries = append(r.diaries, diary)
	return diary, nil
}
func (r *handlerTestRepository) Update(_ context.Context, diary Diary, version, ownerID int) (Diary, error) {
	for i := range r.diaries {
		current := &r.diaries[i]
		if current.ID != diary.ID || current.CreatedBy != ownerID {
			continue
		}
		if current.Version != version {
			return Diary{}, ErrVersionConflict
		}
		diary.CreatedAt, diary.CreatedBy = current.CreatedAt, current.CreatedBy
		diary.UpdatedAt, diary.UpdatedBy = time.Now(), ownerID
		diary.Version = current.Version + 1
		*current = diary
		return diary, nil
	}
	return Diary{}, ErrDiaryNotFound
}
func (r *handlerTestRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for i, diary := range r.diaries {
		if diary.ID == id && diary.CreatedBy == ownerID {
			r.diaries = append(r.diaries[:i], r.diaries[i+1:]...)
			return nil
		}
	}
	return ErrDiaryNotFound
}

type handlerTestPrincipalRepository struct{}

func (handlerTestPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestDiaryAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	repository := &handlerTestRepository{diaries: []Diary{
		{ID: 1, DiaryDate: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), CreatedBy: 42},
		{ID: 2, DiaryDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), CreatedBy: 99},
	}}
	handler, token := newDiaryTestHandler(t, repository)
	listResponse := performDiaryRequest(handler, token, http.MethodGet, "/api/diaries", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []Response
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode diary list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("diary list = %+v, want only diary owned by user 42", list)
	}
	foreignResponse := performDiaryRequest(handler, token, http.MethodGet, "/api/diaries/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign diary status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}
	invalidDateResponse := performDiaryRequest(handler, token, http.MethodPost, "/api/diaries", `{"diaryDate":"not-a-date"}`)
	if invalidDateResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status = %d, want %d", invalidDateResponse.Code, http.StatusBadRequest)
	}
	createResponse := performDiaryRequest(handler, token, http.MethodPost, "/api/diaries", `{"diaryDate":"2026-03-03","todoPlan":"finish API","funPlan":3,"commentActual":"done"}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var createdResponse Response
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createdResponse); err != nil {
		t.Fatalf("decode created diary: %v", err)
	}
	created := repository.diaries[len(repository.diaries)-1]
	if createdResponse.DiaryDate != "2026-03-03" || created.CreatedBy != 42 || created.UpdatedBy != 42 || created.TodoPlan == nil || *created.TodoPlan != "finish API" {
		t.Fatalf("created diary = %+v, response = %+v", created, createdResponse)
	}
	updateResponse := performDiaryRequest(handler, token, http.MethodPut, "/api/diaries/1", `{"diaryDate":"2026-03-04","todoActual":"complete","version":0}`)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.diaries[0].UpdatedBy != 42 || repository.diaries[0].Version != 1 || repository.diaries[0].TodoActual == nil || *repository.diaries[0].TodoActual != "complete" {
		t.Fatalf("updated diary = %+v", repository.diaries[0])
	}
	conflictResponse := performDiaryRequest(handler, token, http.MethodPut, "/api/diaries/1", `{"diaryDate":"2026-03-05","version":0}`)
	if conflictResponse.Code != http.StatusConflict {
		t.Fatalf("version conflict status = %d, want %d", conflictResponse.Code, http.StatusConflict)
	}
	deleteResponse := performDiaryRequest(handler, token, http.MethodDelete, "/api/diaries/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestDiaryAPIsRejectMissingAccessToken(t *testing.T) {
	handler, _ := newDiaryTestHandler(t, &handlerTestRepository{})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/diaries", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func newDiaryTestHandler(t *testing.T, repository Repository) (http.Handler, string) {
	t.Helper()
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
	return issuer.RequireAuthenticated(handlerTestPrincipalRepository{}, "/api/diaries")(mux), token
}

func performDiaryRequest(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
