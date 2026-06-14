package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLibraryEndpointGroupsFolderUploads(t *testing.T) {
	api, conn := testAPI(t)
	userID := seedUser(t, conn, "uploader", "uploader", "active")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	batchID := uuid.NewString()
	if _, err := conn.Exec(`INSERT INTO upload_batches(id, uploader_user_id, source, upload_kind, display_name, source_folder_name, total_files, succeeded_files, failed_files, created_at)
		VALUES (?, ?, 'web', 'folder', ?, ?, 2, 2, 0, ?)`,
		batchID, userID, "Photos_20260614153000", "Photos", now); err != nil {
		t.Fatal(err)
	}
	imageA := uuid.NewString()
	imageB := uuid.NewString()
	if _, err := conn.Exec(`INSERT INTO images(id, uploader_user_id, original_filename, stored_filename, storage_backend, storage_path, url_path, mime_type, extension, file_size, created_at, updated_at)
		VALUES (?, ?, 'b.png', 'b.png', 'localfs', 'test/b.png', ?, 'image/png', 'png', 10, ?, ?),
		       (?, ?, 'a.png', 'a.png', 'localfs', 'test/a.png', ?, 'image/png', 'png', 11, ?, ?)`,
		imageA, userID, "/i/"+imageA, now, now, imageB, userID, "/i/"+imageB, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO upload_batch_items(id, batch_id, image_id, relative_path, original_filename, status)
		VALUES (?, ?, ?, ?, ?, 'success'), (?, ?, ?, ?, ?, 'success')`,
		uuid.NewString(), batchID, imageA, "Photos/b.png", "b.png",
		uuid.NewString(), batchID, imageB, "Photos/a.png", "a.png"); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/library", nil)
	req.AddCookie(testSession(t, api, userID))
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"buckets"`) {
		t.Fatalf("missing buckets response: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"folder_groups"`) {
		t.Fatalf("missing folder groups: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"display_name":"Photos_20260614153000"`) {
		t.Fatalf("missing group display name: %s", rec.Body.String())
	}
	if strings.Index(rec.Body.String(), `"original_filename":"a.png"`) > strings.Index(rec.Body.String(), `"original_filename":"b.png"`) {
		t.Fatalf("expected filename ordering: %s", rec.Body.String())
	}
}
