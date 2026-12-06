package docs

import (
	"net/http"

	httpSwagger "github.com/swaggo/http-swagger/v2"
)

func RegisterRoutes(mux *http.ServeMux, openAPISpecURL string) {
	mux.Handle("GET /swagger/", httpSwagger.Handler(httpSwagger.URL(openAPISpecURL)))
}
