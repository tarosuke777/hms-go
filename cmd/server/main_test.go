package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"hms/internal/activitylogs"
	"hms/internal/artists"
	"hms/internal/assetitems"
	"hms/internal/auth"
	"hms/internal/authors"
	"hms/internal/bookreadinglogs"
	"hms/internal/books"
	"hms/internal/businesses"
	"hms/internal/casts"
	"hms/internal/codinglogs"
	"hms/internal/companies"
	"hms/internal/diaries"
	"hms/internal/foods"
	"hms/internal/gamevideos"
	"hms/internal/images"
	"hms/internal/meallogs"
	"hms/internal/memorynotes"
	"hms/internal/monthlyassetlogs"
	"hms/internal/movies"
	"hms/internal/music"
	"hms/internal/servicelinks"
	"hms/internal/tasks"
	"hms/internal/timecategories"
	"hms/internal/timelogs"
	"hms/internal/trainingmenus"
	"hms/internal/trainings"
	"hms/internal/users"
)

func TestDatabaseDSNReadsComposePasswordSecret(t *testing.T) {
	passwordFile := filepath.Join(t.TempDir(), "mysql-password")
	if err := os.WriteFile(passwordFile, []byte("pass@word\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("MYSQL_DSN", "")
	t.Setenv("MYSQL_PASSWORD", "")
	t.Setenv("MYSQL_PASSWORD_FILE", passwordFile)
	t.Setenv("MYSQL_HOST", "home-db-mariadb")
	t.Setenv("MYSQL_PORT", "3306")
	t.Setenv("MYSQL_DATABASE", "hms")
	t.Setenv("MYSQL_USER", "hms")

	dsn, err := databaseDSN()
	if err != nil {
		t.Fatal(err)
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if config.Passwd != "pass@word" {
		t.Fatalf("password = %q, want password from secret file", config.Passwd)
	}
	if !config.AllowNativePasswords {
		t.Fatal("native password authentication is disabled")
	}
	if config.Addr != "home-db-mariadb:3306" || config.DBName != "hms" || config.User != "hms" {
		t.Fatalf("unexpected database config: %+v", config)
	}
}

func TestRouterGeneratesOpenAPISpecFromRegisteredOperations(t *testing.T) {
	mux := newRouter(
		auth.NewHandler(nil, nil),
		nil,
		users.NewHandler(nil),
		artists.NewHandler(nil),
		casts.NewHandler(nil),
		movies.NewHandler(nil),
		images.NewHandler(nil),
		gamevideos.NewHandler(nil),
		music.NewHandler(nil),
		authors.NewHandler(nil),
		companies.NewHandler(nil),
		books.NewHandler(nil),
		bookreadinglogs.NewHandler(nil),
		trainingmenus.NewHandler(nil),
		trainings.NewHandler(nil),
		tasks.NewHandler(nil),
		codinglogs.NewHandler(nil),
		diaries.NewHandler(nil),
		foods.NewHandler(nil),
		meallogs.NewHandler(nil),
		timecategories.NewHandler(nil),
		timelogs.NewHandler(nil),
		assetitems.NewHandler(nil),
		memorynotes.NewHandler(nil),
		monthlyassetlogs.NewHandler(nil),
		activitylogs.NewHandler(nil),
		businesses.NewHandler(nil),
		servicelinks.NewHandler(nil),
	)
	response := httptest.NewRecorder()

	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/openapi-3.0.json", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want %d", response.Code, http.StatusOK)
	}
	var spec struct {
		OpenAPI    string                                `json:"openapi"`
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			SecuritySchemes map[string]json.RawMessage `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &spec); err != nil {
		t.Fatalf("decode generated OpenAPI spec: %v", err)
	}
	if spec.OpenAPI != "3.0.3" {
		t.Fatalf("OpenAPI version = %q, want 3.0.3", spec.OpenAPI)
	}
	if _, ok := spec.Paths["/api/auth/login"]["post"]; !ok {
		t.Fatal("generated spec is missing POST /api/auth/login")
	}
	if _, ok := spec.Paths["/healthz"]["get"]; !ok {
		t.Fatal("generated spec is missing GET /healthz")
	}
	for path, methods := range map[string][]string{
		"/api/auth/passkeys/registration/options":       {"post"},
		"/api/auth/passkeys/registration/verify":        {"post"},
		"/api/auth/passkeys/authentication/options":     {"post"},
		"/api/auth/passkeys/authentication/verify":      {"post"},
		"/api/auth/passkeys/credentials":                {"get"},
		"/api/auth/passkeys/credentials/{credentialId}": {"delete"},
		"/api/users":                     {"get", "post"},
		"/api/users/{id}":                {"get", "put"},
		"/api/artists":                   {"get", "post"},
		"/api/artists/{id}":              {"get", "put", "delete"},
		"/api/casts":                     {"get", "post"},
		"/api/casts/{id}":                {"get", "put", "delete"},
		"/api/movies":                    {"get", "post"},
		"/api/movies/{id}":               {"get", "put", "delete"},
		"/api/movie-genres":              {"get"},
		"/api/game-videos":               {"get"},
		"/api/game-videos/titles":        {"get"},
		"/api/game-videos/names":         {"get"},
		"/api/game-videos/map":           {"get"},
		"/api/game-videos/target-map":    {"get"},
		"/api/game-videos/{id}":          {"get"},
		"/api/music":                     {"get", "post"},
		"/api/music/{id}":                {"get", "put", "delete"},
		"/api/authors":                   {"get", "post"},
		"/api/authors/{id}":              {"get", "put", "delete"},
		"/api/companies":                 {"get", "post"},
		"/api/companies/{id}":            {"get", "put", "delete"},
		"/api/books":                     {"get", "post"},
		"/api/books/{id}":                {"get", "put", "delete"},
		"/api/book-reading-logs":         {"get", "post"},
		"/api/book-reading-logs/{id}":    {"get", "put", "delete"},
		"/api/foods":                     {"get", "post"},
		"/api/foods/{id}":                {"get", "put", "delete"},
		"/api/meal-logs":                 {"get", "post"},
		"/api/meal-logs/daily-summary":   {"get"},
		"/api/meal-logs/{id}":            {"get", "put", "delete"},
		"/api/time-categories":           {"get", "post"},
		"/api/time-categories/{id}":      {"get", "put", "delete"},
		"/api/time-logs":                 {"get", "post"},
		"/api/time-logs/daily-summary":   {"get"},
		"/api/time-logs/{id}":            {"get", "put", "delete"},
		"/api/asset-items":               {"get", "post"},
		"/api/asset-items/{id}":          {"get", "put", "delete"},
		"/api/memory-notes":              {"get", "post"},
		"/api/memory-notes/{id}":         {"get", "put", "delete"},
		"/api/monthly-asset-logs":                 {"get", "post"},
		"/api/monthly-asset-logs/monthly-summary": {"get"},
		"/api/monthly-asset-logs/{id}":            {"get", "put", "delete"},
		"/api/training-menus":            {"get", "post"},
		"/api/training-menus/{id}":       {"get", "put", "delete"},
		"/api/trainings":                 {"get", "post"},
		"/api/trainings/{id}":            {"get", "put", "delete"},
		"/api/tasks":                     {"get", "post"},
		"/api/tasks/{id}":                {"get", "put", "delete"},
		"/api/target-areas":              {"get"},
		"/api/activity-logs":             {"get", "post"},
		"/api/activity-logs/{id}":        {"get", "put", "delete"},
		"/api/activity-log-target-types": {"get"},
	} {
		for _, method := range methods {
			if _, ok := spec.Paths[path][method]; !ok {
				t.Errorf("generated spec is missing %s %s", method, path)
			}
		}
	}
	if _, ok := spec.Components.SecuritySchemes["bearerAuth"]; !ok {
		t.Fatal("generated spec is missing bearerAuth security scheme")
	}
	for _, field := range []string{"username", "password", "accessToken", "refreshToken"} {
		if !strings.Contains(response.Body.String(), `"`+field+`"`) {
			t.Errorf("generated spec is missing %q schema field", field)
		}
	}
}
