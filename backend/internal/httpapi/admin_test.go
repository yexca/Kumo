package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestPrivateModeAllowsOwnerSessionAndSignedURL(t *testing.T) {
	api, conn := testAPI(t)
	userID := seedUser(t, conn, "uploader", "uploader", "active")
	imageID := seedImage(t, api, conn, userID, []byte("private image"))
	setSetting(t, conn, "global_access_mode", "private")

	req := httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("anonymous private response = %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	req.AddCookie(testSession(t, api, userID))
	rec = httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner private response = %d %s", rec.Code, rec.Body.String())
	}

	signed, err := api.authSvc.SignedImageURL(imageID, time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, signed, nil)
	rec = httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("signed private response = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRefererAllowlistAndNoRefererDeny(t *testing.T) {
	api, conn := testAPI(t)
	userID := seedUser(t, conn, "uploader", "uploader", "active")
	imageID := seedImage(t, api, conn, userID, []byte("referer image"))
	setSetting(t, conn, "no_referer_behavior", "deny")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := conn.Exec(`INSERT INTO allowed_domains(id, pattern, enabled, created_at, updated_at)
		VALUES (?, '*.example.com', 1, ?, ?)`, uuid.NewString(), now, now)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("no referer response = %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	req.Header.Set("Referer", "https://evil.example.net/page")
	rec = httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad referer response = %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	req.Header.Set("Referer", "https://cdn.example.com/page")
	rec = httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("allowed referer response = %d %s", rec.Code, rec.Body.String())
	}
}

func TestAnonymousRateLimit(t *testing.T) {
	api, conn := testAPI(t)
	userID := seedUser(t, conn, "uploader", "uploader", "active")
	imageID := seedImage(t, api, conn, userID, []byte("limited image"))
	setSetting(t, conn, "anonymous_rate_limit", 1)
	setSetting(t, conn, "anonymous_rate_window", 60)

	req := httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("first anonymous response = %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/i/"+imageID, nil)
	rec = httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("limited anonymous response = %d %s", rec.Code, rec.Body.String())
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

func seedImage(t *testing.T, api *API, conn *sql.DB, uploaderID string, content []byte) string {
	t.Helper()
	id := uuid.NewString()
	storagePath := filepath.ToSlash(filepath.Join("test", id+".txt"))
	fullPath := filepath.Join(api.cfg.UploadPath, filepath.FromSlash(storagePath))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := conn.Exec(`INSERT INTO images(id, uploader_user_id, original_filename, stored_filename, storage_backend, storage_path, url_path, mime_type, extension, file_size, created_at, updated_at)
		VALUES (?, ?, 'test.txt', ?, 'localfs', ?, ?, 'text/plain', 'txt', ?, ?, ?)`,
		id, uploaderID, id+".txt", storagePath, "/i/"+id, len(content), now, now)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func setSetting(t *testing.T, conn *sql.DB, key string, value any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`INSERT INTO settings(key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, string(encoded), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
}

func testSession(t *testing.T, api *API, userID string) *http.Cookie {
	t.Helper()
	token, expires, err := api.authSvc.CreateSession(userID, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return api.authSvc.Cookie(token, expires)
}
