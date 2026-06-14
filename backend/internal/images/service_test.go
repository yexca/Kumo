package images

import (
	"context"
	"mime/multipart"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/config"
	"image-host/backend/internal/db"
	"image-host/backend/internal/storage"
)

func TestCreateBatchAllowsPartialSuccess(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.RunMigrations(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	userID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = conn.Exec(`INSERT INTO users(id, username, display_name, password_hash, role, status, created_at, updated_at)
		VALUES (?, 'uploader', 'Uploader', 'unused', 'uploader', 'active', ?, ?)`, userID, now, now)
	if err != nil {
		t.Fatal(err)
	}

	files := multipartFiles(t, []testUploadFile{
		{name: "cat.png", content: append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("payload")...)},
		{name: "evil.jpg", content: []byte("MZnot an image")},
	})
	svc := NewService(conn, config.Config{
		PublicBaseURL:  "http://localhost:7651",
		UploadPath:     t.TempDir(),
		MaxUploadBytes: 1024 * 1024,
		MaxBatchFiles:  10,
	}, storage.NewLocalFS(t.TempDir()))

	result, err := svc.CreateBatch(context.Background(), userID, "test", files, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.SucceededFiles != 1 || result.FailedFiles != 1 {
		t.Fatalf("unexpected batch counts: %+v", result)
	}
	if result.Items[1].ErrorCode != "executable_rejected" {
		t.Fatalf("unexpected failed item: %+v", result.Items[1])
	}
	var imageCount int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM images`).Scan(&imageCount); err != nil {
		t.Fatal(err)
	}
	if imageCount != 1 {
		t.Fatalf("images count = %d", imageCount)
	}
}

func TestFolderBatchCreatesLibraryGroup(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.RunMigrations(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	userID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = conn.Exec(`INSERT INTO users(id, username, display_name, password_hash, role, status, created_at, updated_at)
		VALUES (?, 'uploader', 'Uploader', 'unused', 'uploader', 'active', ?, ?)`, userID, now, now)
	if err != nil {
		t.Fatal(err)
	}

	files := multipartFiles(t, []testUploadFile{
		{name: "b.png", content: append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("payload-b")...)},
		{name: "a.png", content: append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("payload-a")...)},
	})
	svc := NewService(conn, config.Config{
		PublicBaseURL:  "http://localhost:7651",
		UploadPath:     t.TempDir(),
		MaxUploadBytes: 1024 * 1024,
		MaxBatchFiles:  10,
	}, storage.NewLocalFS(t.TempDir()))

	result, err := svc.CreateBatchWithOptions(context.Background(), userID, "test", files, []string{"Photos/b.png", "Photos/a.png"}, BatchOptions{UploadKind: "folder"})
	if err != nil {
		t.Fatal(err)
	}
	if result.UploadKind != "folder" || !strings.HasPrefix(result.DisplayName, "Photos-") {
		t.Fatalf("unexpected folder batch: %+v", result)
	}
	groups, err := svc.Library(context.Background(), LibraryOptions{UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("groups count = %d", len(groups))
	}
	if groups[0].DisplayName != result.DisplayName || groups[0].Sort != "filename_asc" {
		t.Fatalf("unexpected group: %+v", groups[0])
	}
	if len(groups[0].Images) != 2 || groups[0].Images[0].OriginalFilename != "a.png" {
		t.Fatalf("unexpected image order: %+v", groups[0].Images)
	}
}

type testUploadFile struct {
	name    string
	content []byte
}

func multipartFiles(t *testing.T, files []testUploadFile) []*multipart.FileHeader {
	t.Helper()
	body := &strings.Builder{}
	writer := multipart.NewWriter(body)
	for _, file := range files {
		part, err := writer.CreateFormFile("files", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/upload", strings.NewReader(body.String()))
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if err := request.ParseMultipartForm(1024 * 1024); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = request.MultipartForm.RemoveAll()
	})
	return request.MultipartForm.File["files"]
}
