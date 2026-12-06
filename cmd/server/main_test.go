package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-sql-driver/mysql"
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
	if config.Addr != "home-db-mariadb:3306" || config.DBName != "hms" || config.User != "hms" {
		t.Fatalf("unexpected database config: %+v", config)
	}
}
