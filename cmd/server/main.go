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

	"github.com/go-sql-driver/mysql"
	"hms/internal/auth"
	"hms/internal/docs"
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

	mux := http.NewServeMux()

	users := auth.NewSQLUserRepository(db)
	authenticator := auth.NewDatabaseAuthenticator(users)
	auth.RegisterRoutes(mux, auth.NewHandler(authenticator, issuer))
	docs.RegisterRoutes(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("HTTP server listening on %s", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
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
		User:   user,
		Passwd: password,
		Net:    "tcp",
		Addr:   net.JoinHostPort(host, port),
		DBName: database,
		Params: map[string]string{"parseTime": "true"},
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
