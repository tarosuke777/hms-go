package users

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

type principalRepository struct{}

func (principalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	if name == "admin" {
		return auth.Principal{ID: 4, Username: name, Role: auth.RoleAdmin}, nil
	}
	return auth.Principal{}, auth.ErrUserNotFound
}

func TestAdminCanListGetCreateAndUpdateUsers(t *testing.T) {
	repository := &serviceRepository{}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(repository)))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.GenerateAccessToken("admin")
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAdmin(principalRepository{})(mux)

	listRequest := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	listRequest.Header.Set("Authorization", "Bearer "+token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}

	getRequest := httptest.NewRequest(http.MethodGet, "/api/users/7", nil)
	getRequest.Header.Set("Authorization", "Bearer "+token)
	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, getRequest)
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d; body=%s", getResponse.Code, http.StatusOK, getResponse.Body)
	}
	var getBody map[string]any
	if err := json.Unmarshal(getResponse.Body.Bytes(), &getBody); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	if getBody["id"] != float64(7) || getBody["name"] != "admin" {
		t.Fatalf("get response = %v, want user 7", getBody)
	}
	if _, ok := getBody["password"]; ok {
		t.Fatal("get response exposed password")
	}

	createRequest := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(
		`{"name":"new-user","password":"secret123"}`,
	))
	createRequest.Header.Set("Authorization", "Bearer "+token)
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)

	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var response map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if _, ok := response["password"]; ok {
		t.Fatal("create response exposed password")
	}
	if repository.createdActorID != 4 || repository.createdRole != auth.RoleGeneral {
		t.Fatalf("create audit/role = %d/%d, want actor 4 and GENERAL", repository.createdActorID, repository.createdRole)
	}

	updateRequest := httptest.NewRequest(http.MethodPut, "/api/users/7", strings.NewReader(
		`{"name":"updated-user","role":"ADMIN","version":0}`,
	))
	updateRequest.Header.Set("Authorization", "Bearer "+token)
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)

	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.updatedActorID != 4 || repository.updatedRole != auth.RoleAdmin {
		t.Fatalf("update audit/role = %d/%d, want actor 4 and ADMIN", repository.updatedActorID, repository.updatedRole)
	}
	if repository.updatedPasswordHash != nil {
		t.Fatal("update without password should not replace stored password")
	}
}

func TestUserListRequiresAdminAccessToken(t *testing.T) {
	repository := &serviceRepository{}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(repository)))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAdmin(principalRepository{})(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
