package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestRunMigrationsIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "0001_test.sql"), []byte(`CREATE TABLE example (id TEXT PRIMARY KEY);`), 0o644); err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := RunMigrations(conn, dir); err != nil {
		t.Fatalf("first RunMigrations() error = %v", err)
	}
	if err := RunMigrations(conn, dir); err != nil {
		t.Fatalf("second RunMigrations() error = %v", err)
	}
}
