package images

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeOriginalFilename(t *testing.T) {
	base, ext, err := sanitizeOriginalFilename("cat photo!.JPEG")
	if err != nil {
		t.Fatal(err)
	}
	if base != "cat_photo" || ext != ".jpeg" {
		t.Fatalf("got base=%q ext=%q", base, ext)
	}
}

func TestPathTraversalFilenameRejected(t *testing.T) {
	_, _, err := sanitizeOriginalFilename("../cat.jpg")
	if err == nil {
		t.Fatal("expected traversal filename to be rejected")
	}
	var uploadErr UploadError
	if !errors.As(err, &uploadErr) || uploadErr.Code != "invalid_filename" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateTempFileRejectsExecutableRenamedAsJPEG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evil.jpg")
	if err := os.WriteFile(path, []byte("MZnot really an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := ValidateTempFile(path, "evil.jpg", false)
	var uploadErr UploadError
	if !errors.As(err, &uploadErr) || uploadErr.Code != "executable_rejected" {
		t.Fatalf("expected executable_rejected, got %v", err)
	}
}

func TestValidateTempFileRejectsSVGByDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "icon.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := ValidateTempFile(path, "icon.svg", false)
	var uploadErr UploadError
	if !errors.As(err, &uploadErr) || uploadErr.Code != "svg_disabled" {
		t.Fatalf("expected svg_disabled, got %v", err)
	}
}

func TestValidateTempFileAcceptsPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cat.png")
	content := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("payload")...)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ValidateTempFile(path, "cat.png", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.MIMEType != "image/png" || got.Extension != "png" {
		t.Fatalf("unexpected validation result: %+v", got)
	}
}
