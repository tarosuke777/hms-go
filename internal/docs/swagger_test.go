package docs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSwaggerRoutesServeUIAndOpenAPISpec(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux)

	specResponse := httptest.NewRecorder()
	mux.ServeHTTP(specResponse, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))
	if specResponse.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want %d", specResponse.Code, http.StatusOK)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(specResponse.Body.Bytes(), &spec); err != nil {
		t.Fatalf("decode OpenAPI spec: %v", err)
	}
	if _, ok := spec.Paths["/api/auth/login"]["post"]; !ok {
		t.Fatal("OpenAPI spec is missing POST /api/auth/login")
	}

	uiResponse := httptest.NewRecorder()
	mux.ServeHTTP(uiResponse, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if uiResponse.Code != http.StatusOK {
		t.Fatalf("Swagger UI status = %d, want %d", uiResponse.Code, http.StatusOK)
	}
}
