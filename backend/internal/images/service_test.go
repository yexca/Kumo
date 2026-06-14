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
	if result.UploadKind != "folder" || !strings.HasPrefix(result.DisplayName, "Photos_") {
		t.Fatalf("unexpected folder batch: %+v", result)
	}
	buckets, err := svc.Library(context.Background(), LibraryOptions{UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 1 {
		t.Fatalf("buckets count = %d", len(buckets))
	}
	if len(buckets[0].FolderGroups) != 1 || len(buckets[0].LooseImages) != 0 {
		t.Fatalf("unexpected bucket: %+v", buckets[0])
	}
	group := buckets[0].FolderGroups[0]
	if group.DisplayName != result.DisplayName || group.Sort != "filename_asc" || group.DefaultSort != "filename_asc" {
		t.Fatalf("unexpected group: %+v", group)
	}
	if len(group.Images) != 2 || group.Images[0].OriginalFilename != "a.png" {
		t.Fatalf("unexpected image order: %+v", group.Images)
	}
}

func TestLibraryBucketsGroupLooseImagesAndFolders(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.RunMigrations(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	userID := uuid.NewString()
	createdAt := "2026-06-14T06:30:00Z"
	olderAt := "2026-06-14T05:30:00Z"
	monthAt := "2026-05-30T06:30:00Z"
	if _, err := conn.Exec(`INSERT INTO users(id, username, display_name, password_hash, role, status, created_at, updated_at)
		VALUES (?, 'uploader', 'Uploader', 'unused', 'uploader', 'active', ?, ?)`, userID, createdAt, createdAt); err != nil {
		t.Fatal(err)
	}
	folderA := uuid.NewString()
	folderB := uuid.NewString()
	if _, err := conn.Exec(`INSERT INTO upload_batches(id, uploader_user_id, source, upload_kind, display_name, source_folder_name, total_files, succeeded_files, failed_files, created_at)
		VALUES (?, ?, 'web', 'folder', 'Photos_20260614063000', 'Photos', 1, 1, 0, ?),
		       (?, ?, 'web', 'folder', 'Photos_20260614053000', 'Photos', 1, 1, 0, ?)`,
		folderA, userID, createdAt, folderB, userID, olderAt); err != nil {
		t.Fatal(err)
	}
	folderImageA := uuid.NewString()
	folderImageB := uuid.NewString()
	looseNew := uuid.NewString()
	looseOld := uuid.NewString()
	otherMonth := uuid.NewString()
	if _, err := conn.Exec(`INSERT INTO images(id, uploader_user_id, original_filename, stored_filename, storage_backend, storage_path, url_path, mime_type, extension, file_size, created_at, updated_at)
		VALUES (?, ?, 'folder-a.png', 'folder-a.png', 'localfs', 'test/folder-a.png', ?, 'image/png', 'png', 10, ?, ?),
		       (?, ?, 'folder-b.png', 'folder-b.png', 'localfs', 'test/folder-b.png', ?, 'image/png', 'png', 10, ?, ?),
		       (?, ?, 'loose-new.png', 'loose-new.png', 'localfs', 'test/loose-new.png', ?, 'image/png', 'png', 10, ?, ?),
		       (?, ?, 'loose-old.png', 'loose-old.png', 'localfs', 'test/loose-old.png', ?, 'image/png', 'png', 10, ?, ?),
		       (?, ?, 'may.png', 'may.png', 'localfs', 'test/may.png', ?, 'image/png', 'png', 10, ?, ?)`,
		folderImageA, userID, "/i/"+folderImageA, createdAt, createdAt,
		folderImageB, userID, "/i/"+folderImageB, olderAt, olderAt,
		looseNew, userID, "/i/"+looseNew, createdAt, createdAt,
		looseOld, userID, "/i/"+looseOld, olderAt, olderAt,
		otherMonth, userID, "/i/"+otherMonth, monthAt, monthAt); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO upload_batch_items(id, batch_id, image_id, relative_path, original_filename, status)
		VALUES (?, ?, ?, 'Photos/folder-a.png', 'folder-a.png', 'success'),
		       (?, ?, ?, 'Photos/folder-b.png', 'folder-b.png', 'success')`,
		uuid.NewString(), folderA, folderImageA, uuid.NewString(), folderB, folderImageB); err != nil {
		t.Fatal(err)
	}

	svc := NewService(conn, config.Config{PublicBaseURL: "http://localhost:7651"}, storage.NewLocalFS(t.TempDir()))
	buckets, err := svc.Library(context.Background(), LibraryOptions{UserID: userID, GroupScale: "day"})
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 2 || buckets[0].BucketID != "day-2026-06-14" {
		t.Fatalf("unexpected buckets: %+v", buckets)
	}
	if len(buckets[0].FolderGroups) != 2 || buckets[0].FolderGroups[0].GroupID != folderA || buckets[0].FolderGroups[1].GroupID != folderB {
		t.Fatalf("folder groups were not preserved and ordered: %+v", buckets[0].FolderGroups)
	}
	if len(buckets[0].LooseImages) != 2 || buckets[0].LooseImages[0].OriginalFilename != "loose-new.png" {
		t.Fatalf("unexpected loose images: %+v", buckets[0].LooseImages)
	}

	monthBuckets, err := svc.Library(context.Background(), LibraryOptions{UserID: userID, GroupScale: "month", FolderImageSort: "created_desc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(monthBuckets) != 2 || monthBuckets[0].BucketID != "month-2026-06" {
		t.Fatalf("unexpected month buckets: %+v", monthBuckets)
	}
	if monthBuckets[0].FolderGroups[0].Sort != "created_desc" {
		t.Fatalf("folder sort override missing: %+v", monthBuckets[0].FolderGroups[0])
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
