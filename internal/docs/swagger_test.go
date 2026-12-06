package docs

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSwaggerRouteServesUI(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, "/openapi.json")

	uiResponse := httptest.NewRecorder()
	mux.ServeHTTP(uiResponse, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if uiResponse.Code != http.StatusOK {
		t.Fatalf("Swagger UI status = %d, want %d", uiResponse.Code, http.StatusOK)
	}
}
