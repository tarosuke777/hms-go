package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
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
	"hms/internal/docs"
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

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dsn, err := databaseDSN()
	if err != nil {
		return err
	}
	jwtSecret, err := secretFromEnvOrFile("JWT_SECRET", "JWT_SECRET_FILE")
	if err != nil {
		return err
	}
	issuer, err := auth.NewJWTTokenIssuer(
		jwtSecret,
		24*time.Hour,
		30*24*time.Hour,
	)
	if err != nil {
		return err
	}
	webAuthnConfig, allowedOrigins, err := auth.WebAuthnConfigFromEnv()
	if err != nil {
		return err
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return err
	}

	authUsers := auth.NewSQLUserRepository(db)
	authenticator := auth.NewDatabaseAuthenticator(authUsers)
	passkeyHandler, err := auth.NewPasskeyHandler(
		authUsers,
		auth.NewSQLPasskeyRepository(db),
		issuer,
		webAuthnConfig,
	)
	if err != nil {
		return err
	}
	userRepository := users.NewSQLRepository(db)
	userHandler := users.NewHandler(users.NewService(userRepository))
	artistRepository := artists.NewSQLRepository(db)
	artistHandler := artists.NewHandler(artists.NewService(artistRepository))
	castRepository := casts.NewSQLRepository(db)
	castHandler := casts.NewHandler(casts.NewService(castRepository))
	movieRepository := movies.NewSQLRepository(db)
	movieHandler := movies.NewHandler(movies.NewService(movieRepository))
	imageHandler := images.NewHandler(images.NewService(images.NewSQLRepository(db)))
	gameVideoService, err := gamevideos.NewService(
		gamevideos.NewSQLRepository(db),
		gamevideos.ConfigFromEnv(),
	)
	if err != nil {
		return err
	}
	gameVideoHandler := gamevideos.NewHandler(gameVideoService)
	musicRepository := music.NewSQLRepository(db)
	musicHandler := music.NewHandler(music.NewService(musicRepository))
	authorRepository := authors.NewSQLRepository(db)
	authorHandler := authors.NewHandler(authors.NewService(authorRepository))
	companyRepository := companies.NewSQLRepository(db)
	companyHandler := companies.NewHandler(companies.NewService(companyRepository))
	businessHandler := businesses.NewHandler(businesses.NewService(businesses.NewSQLRepository(db)))
	serviceLinkHandler := servicelinks.NewHandler(servicelinks.NewService(servicelinks.NewSQLRepository(db)))
	bookRepository := books.NewSQLRepository(db)
	bookHandler := books.NewHandler(books.NewService(bookRepository))
	bookReadingLogRepository := bookreadinglogs.NewSQLRepository(db)
	bookReadingLogHandler := bookreadinglogs.NewHandler(bookreadinglogs.NewService(bookReadingLogRepository))
	trainingMenuRepository := trainingmenus.NewSQLRepository(db)
	trainingMenuHandler := trainingmenus.NewHandler(trainingmenus.NewService(trainingMenuRepository))
	trainingRepository := trainings.NewSQLRepository(db)
	trainingHandler := trainings.NewHandler(trainings.NewService(trainingRepository))
	taskRepository := tasks.NewSQLRepository(db)
	taskHandler := tasks.NewHandler(tasks.NewService(taskRepository))
	activityLogRepository := activitylogs.NewSQLRepository(db)
	activityLogHandler := activitylogs.NewHandler(activitylogs.NewService(activityLogRepository, activityLogRepository))
	codingLogRepository := codinglogs.NewSQLRepository(db)
	codingLogHandler := codinglogs.NewHandler(codinglogs.NewService(codingLogRepository))
	diaryHandler := diaries.NewHandler(diaries.NewService(diaries.NewSQLRepository(db)))
	foodHandler := foods.NewHandler(foods.NewService(foods.NewSQLRepository(db)))
	mealLogHandler := meallogs.NewHandler(meallogs.NewService(meallogs.NewSQLRepository(db)))
	timeCategoryHandler := timecategories.NewHandler(timecategories.NewService(timecategories.NewSQLRepository(db)))
	timeLogHandler := timelogs.NewHandler(timelogs.NewService(timelogs.NewSQLRepository(db)))
	assetItemHandler := assetitems.NewHandler(assetitems.NewService(assetitems.NewSQLRepository(db)))
	memoryNoteHandler := memorynotes.NewHandler(memorynotes.NewService(memorynotes.NewSQLRepository(db)))
	monthlyAssetLogHandler := monthlyassetlogs.NewHandler(monthlyassetlogs.NewService(monthlyassetlogs.NewSQLRepository(db)))

	server := &http.Server{
		Addr: ":8080",
		Handler: auth.CORS(allowedOrigins)(issuer.RequireAuthenticated(authUsers,
			"/api/artists",
			"/api/music",
			"/api/casts",
			"/api/movies",
			"/api/images",
			"/api/movie-genres",
			"/api/game-videos",
			"/api/authors",
			"/api/companies",
			"/api/businesses",
			"/api/service-links",
			"/api/books",
			"/api/book-reading-logs",
			"/api/training-menus",
			"/api/trainings",
			"/api/tasks",
			"/api/target-areas",
			"/api/activity-logs",
			"/api/activity-log-target-types",
			"/api/coding-logs",
			"/api/diaries",
			"/api/foods",
			"/api/meal-logs",
			"/api/time-categories",
			"/api/time-logs",
			"/api/asset-items",
			"/api/memory-notes",
			"/api/monthly-asset-logs",
			"/api/auth/passkeys/registration",
			"/api/auth/passkeys/credentials",
		)(issuer.RequireAdmin(authUsers)(newRouter(
			auth.NewHandler(authenticator, issuer),
			passkeyHandler,
			userHandler,
			artistHandler,
			castHandler,
			movieHandler,
			imageHandler,
			gameVideoHandler,
			musicHandler,
			authorHandler,
			companyHandler,
			bookHandler,
			bookReadingLogHandler,
			trainingMenuHandler,
			trainingHandler,
			taskHandler,
			codingLogHandler,
			diaryHandler,
			foodHandler,
			mealLogHandler,
			timeCategoryHandler,
			timeLogHandler,
			assetItemHandler,
			memoryNoteHandler,
			monthlyAssetLogHandler,
			activityLogHandler,
			businessHandler,
			serviceLinkHandler,
		)))),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("HTTP server listening on %s", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newRouter(
	authHandler *auth.Handler,
	passkeyHandler *auth.PasskeyHandler,
	userHandler *users.Handler,
	artistHandler *artists.Handler,
	castHandler *casts.Handler,
	movieHandler *movies.Handler,
	imageHandler *images.Handler,
	gameVideoHandler *gamevideos.Handler,
	musicHandler *music.Handler,
	authorHandler *authors.Handler,
	companyHandler *companies.Handler,
	bookHandler *books.Handler,
	bookReadingLogHandler *bookreadinglogs.Handler,
	trainingMenuHandler *trainingmenus.Handler,
	trainingHandler *trainings.Handler,
	taskHandler *tasks.Handler,
	codingLogHandler *codinglogs.Handler,
	diaryHandler *diaries.Handler,
	foodHandler *foods.Handler,
	mealLogHandler *meallogs.Handler,
	timeCategoryHandler *timecategories.Handler,
	timeLogHandler *timelogs.Handler,
	assetItemHandler *assetitems.Handler,
	memoryNoteHandler *memorynotes.Handler,
	monthlyAssetLogHandler *monthlyassetlogs.Handler,
	activityLogHandler *activitylogs.Handler,
	businessHandler *businesses.Handler,
	serviceLinkHandler *servicelinks.Handler,
) *http.ServeMux {
	mux := http.NewServeMux()
	config := huma.DefaultConfig("HMS Go API", "1.0.0")
	config.DocsPath = ""
	config.OpenAPI.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
		},
	}
	api := humago.New(mux, config)

	auth.RegisterRoutes(api, authHandler)
	auth.RegisterPasskeyRoutes(api, passkeyHandler)
	users.RegisterRoutes(api, userHandler)
	artists.RegisterRoutes(api, artistHandler)
	casts.RegisterRoutes(api, castHandler)
	movies.RegisterRoutes(api, movieHandler)
	images.RegisterRoutes(api, imageHandler)
	movies.RegisterGenreRoutes(api)
	gamevideos.RegisterRoutes(api, gameVideoHandler)
	music.RegisterRoutes(api, musicHandler)
	authors.RegisterRoutes(api, authorHandler)
	companies.RegisterRoutes(api, companyHandler)
	businesses.RegisterRoutes(api, businessHandler)
	servicelinks.RegisterRoutes(api, serviceLinkHandler)
	books.RegisterRoutes(api, bookHandler)
	bookreadinglogs.RegisterRoutes(api, bookReadingLogHandler)
	trainingmenus.RegisterRoutes(api, trainingMenuHandler)
	trainings.RegisterRoutes(api, trainingHandler)
	tasks.RegisterRoutes(api, taskHandler)
	codinglogs.RegisterRoutes(api, codingLogHandler)
	diaries.RegisterRoutes(api, diaryHandler)
	foods.RegisterRoutes(api, foodHandler)
	meallogs.RegisterRoutes(api, mealLogHandler)
	timecategories.RegisterRoutes(api, timeCategoryHandler)
	timelogs.RegisterRoutes(api, timeLogHandler)
	assetitems.RegisterRoutes(api, assetItemHandler)
	memorynotes.RegisterRoutes(api, memoryNoteHandler)
	monthlyassetlogs.RegisterRoutes(api, monthlyAssetLogHandler)
	if activityLogHandler != nil {
		activitylogs.RegisterRoutes(api, activityLogHandler)
	}
	huma.Register(api, huma.Operation{
		OperationID:   "health",
		Method:        http.MethodGet,
		Path:          "/healthz",
		Summary:       "Check whether the API process is running",
		Tags:          []string{"Health"},
		DefaultStatus: http.StatusOK,
	}, func(context.Context, *struct{}) (*struct{}, error) {
		return &struct{}{}, nil
	})
	docs.RegisterRoutes(mux, "/openapi-3.0.json")
	return mux
}

func databaseDSN() (string, error) {
	if dsn := os.Getenv("MYSQL_DSN"); dsn != "" {
		return dsn, nil
	}

	password, err := secretFromEnvOrFile("MYSQL_PASSWORD", "MYSQL_PASSWORD_FILE")
	if err != nil {
		return "", err
	}
	host := os.Getenv("MYSQL_HOST")
	user := os.Getenv("MYSQL_USER")
	database := os.Getenv("MYSQL_DATABASE")
	if host == "" || user == "" || database == "" {
		return "", errors.New("MYSQL_HOST, MYSQL_USER, and MYSQL_DATABASE are required when MYSQL_DSN is unset")
	}
	port := os.Getenv("MYSQL_PORT")
	if port == "" {
		port = "3306"
	}

	return (&mysql.Config{
		User:                 user,
		Passwd:               password,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(host, port),
		DBName:               database,
		AllowNativePasswords: true,
		Params:               map[string]string{"parseTime": "true"},
	}).FormatDSN(), nil
}

func secretFromEnvOrFile(environmentVariable, fileVariable string) (string, error) {
	if value := os.Getenv(environmentVariable); value != "" {
		return value, nil
	}
	path := os.Getenv(fileVariable)
	if path == "" {
		return "", fmt.Errorf("%s or %s is required", environmentVariable, fileVariable)
	}
	value, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", fileVariable, err)
	}
	return strings.TrimRight(string(value), "\r\n"), nil
}
