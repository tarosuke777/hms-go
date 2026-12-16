package companies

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
	companies []Company
}

func (r *testRepository) ListByOwner(_ context.Context, ownerID int) ([]Company, error) {
	result := make([]Company, 0)
	for _, company := range r.companies {
		if company.CreatedBy == ownerID {
			result = append(result, company)
		}
	}
	return result, nil
}

func (r *testRepository) FindByIDAndOwner(_ context.Context, id, ownerID int) (Company, error) {
	for _, company := range r.companies {
		if company.ID == id && company.CreatedBy == ownerID {
			return company, nil
		}
	}
	return Company{}, ErrCompanyNotFound
}

func (r *testRepository) Create(_ context.Context, name string, note, history *string, ownerID int) (Company, error) {
	now := time.Now()
	company := Company{
		ID: 3, Name: name, Note: note, JobApplicationHistory: history,
		CreatedAt: now, UpdatedAt: now, CreatedBy: ownerID, UpdatedBy: ownerID,
	}
	r.companies = append(r.companies, company)
	return company, nil
}

func (r *testRepository) Update(_ context.Context, id int, name string, note, history *string, version, ownerID int) (Company, error) {
	for index := range r.companies {
		company := &r.companies[index]
		if company.ID != id || company.CreatedBy != ownerID {
			continue
		}
		if company.Version != version {
			return Company{}, ErrVersionConflict
		}
		company.Name = name
		company.Note = note
		company.JobApplicationHistory = history
		company.UpdatedBy = ownerID
		company.UpdatedAt = time.Now()
		company.Version++
		return *company, nil
	}
	return Company{}, ErrCompanyNotFound
}

func (r *testRepository) DeleteByIDAndOwner(_ context.Context, id, ownerID int) error {
	for index, company := range r.companies {
		if company.ID == id && company.CreatedBy == ownerID {
			r.companies = append(r.companies[:index], r.companies[index+1:]...)
			return nil
		}
	}
	return ErrCompanyNotFound
}

type testPrincipalRepository struct{}

func (testPrincipalRepository) FindPrincipalByName(_ context.Context, name string) (auth.Principal, error) {
	return auth.Principal{ID: 42, Username: name, Role: auth.RoleGeneral}, nil
}

func TestCompanyAPIsAreAuthenticatedAndScopedToCurrentUser(t *testing.T) {
	note := "recruiting"
	repository := &testRepository{
		companies: []Company{
			{ID: 1, Name: "Owned", Note: &note, CreatedBy: 42},
			{ID: 2, Name: "Other user's", CreatedBy: 99},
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
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/companies")(mux)

	listResponse := performCompanyRequest(handler, token, http.MethodGet, "/api/companies", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body=%s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var list []CompanyResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode company list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 || list[0].Note == nil || *list[0].Note != note {
		t.Fatalf("company list = %+v, want only current user's company and its note", list)
	}

	foreignResponse := performCompanyRequest(handler, token, http.MethodGet, "/api/companies/2", "")
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign company status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}

	createResponse := performCompanyRequest(
		handler, token, http.MethodPost, "/api/companies",
		`{"name":"New company","note":"Hiring","jobApplicationHistory":"Applied"}`,
	)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	created := repository.companies[len(repository.companies)-1]
	if created.CreatedBy != 42 || created.UpdatedBy != 42 || created.Note == nil || *created.Note != "Hiring" ||
		created.JobApplicationHistory == nil || *created.JobApplicationHistory != "Applied" {
		t.Fatalf("created company = %+v; expected authenticated user and submitted fields", created)
	}

	updateResponse := performCompanyRequest(
		handler, token, http.MethodPut, "/api/companies/1",
		`{"name":"Updated","note":"Follow up","jobApplicationHistory":"Interview","version":0}`,
	)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body=%s", updateResponse.Code, http.StatusOK, updateResponse.Body)
	}
	if repository.companies[0].UpdatedBy != 42 || repository.companies[0].Version != 1 ||
		repository.companies[0].JobApplicationHistory == nil ||
		*repository.companies[0].JobApplicationHistory != "Interview" {
		t.Fatalf("updated company = %+v; want updater 42, version 1, and updated fields", repository.companies[0])
	}

	deleteResponse := performCompanyRequest(handler, token, http.MethodDelete, "/api/companies/1", "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body=%s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
}

func TestCompanyAPIRejectsMissingAccessToken(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test API", "1.0.0"))
	RegisterRoutes(api, NewHandler(NewService(&testRepository{})))
	issuer, err := auth.NewJWTTokenIssuer("local-test-secret-with-at-least-32-bytes", time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := issuer.RequireAuthenticated(testPrincipalRepository{}, "/api/companies")(mux)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/companies", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestValidateCompanyEnforcesEntityNameLimit(t *testing.T) {
	if err := validateCompany(strings.Repeat("x", 255), 1); err != nil {
		t.Fatalf("valid 255-character name rejected: %v", err)
	}
	if err := validateCompany(strings.Repeat("x", 256), 1); err != ErrInvalidCompany {
		t.Fatalf("256-character name error = %v, want %v", err, ErrInvalidCompany)
	}
}

func performCompanyRequest(handler http.Handler, token string, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
