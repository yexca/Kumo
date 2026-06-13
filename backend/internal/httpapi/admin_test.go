package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/config"
	"image-host/backend/internal/db"
	"image-host/backend/internal/logging"
)

func TestAdminCannotModifySuperAdmin(t *testing.T) {
	api, conn := testAPI(t)
	superID := seedUser(t, conn, "root", "super_admin", "active")
	adminID := seedUser(t, conn, "admin", "admin", "active")
	cookie := testSession(t, api, adminID)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+superID, bytes.NewBufferString(`{"status":"disabled"}`))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestLastSuperAdminCannotBeDemoted(t *testing.T) {
	api, conn := testAPI(t)
	superID := seedUser(t, conn, "root", "super_admin", "active")
	cookie := testSession(t, api, superID)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+superID, bytes.NewBufferString(`{"role":"admin"}`))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "last_super_admin" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestDisabledUserBearerTokenIsRejected(t *testing.T) {
	api, conn := testAPI(t)
	userID := seedUser(t, conn, "uploader", "uploader", "active")
	token := "ihp_test-token"
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := conn.Exec(`INSERT INTO api_tokens(id, user_id, name, token_hash, created_at)
		VALUES (?, ?, 'test', ?, ?)`, uuid.NewString(), userID, api.authSvc.HashToken(token), now)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"authenticated":true`)) {
		t.Fatalf("active token response = %d %s", rec.Code, rec.Body.String())
	}

	_, err = conn.Exec(`UPDATE users SET status = 'disabled' WHERE id = ?`, userID)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"authenticated":false`)) {
		t.Fatalf("disabled token response = %d %s", rec.Code, rec.Body.String())
	}
}

func testAPI(t *testing.T) (*API, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.RunMigrations(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	logger, err := logging.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(logger.Close)
	cfg := config.Config{
		PublicBaseURL:     "http://localhost:7651",
		UploadPath:        t.TempDir(),
		LogPath:           t.TempDir(),
		SigningSecret:     "test-secret",
		DefaultAccessMode: "public",
		MaxUploadBytes:    1024 * 1024,
		MaxBatchFiles:     10,
	}
	return New(Dependencies{DB: conn, Config: cfg, Logger: logger}), conn
}

func seedUser(t *testing.T, conn *sql.DB, username, role, status string) string {
	t.Helper()
	hash, err := auth.HashPassword("password")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = conn.Exec(`INSERT INTO users(id, username, display_name, password_hash, role, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, username, username, hash, role, status, now, now)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testSession(t *testing.T, api *API, userID string) *http.Cookie {
	t.Helper()
	token, expires, err := api.authSvc.CreateSession(userID, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return api.authSvc.Cookie(token, expires)
}
