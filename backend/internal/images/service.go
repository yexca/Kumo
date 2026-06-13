package images

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/config"
	"image-host/backend/internal/storage"
)

type Service struct {
	db      *sql.DB
	cfg     config.Config
	storage storage.Backend
}

type UploadResult struct {
	ImageID          string `json:"image_id"`
	OriginalFilename string `json:"original_filename"`
	StoredFilename   string `json:"stored_filename"`
	URL              string `json:"url"`
	URLPath          string `json:"url_path"`
	FileSize         int64  `json:"file_size"`
	MIMEType         string `json:"mime_type"`
	UploadedAt       string `json:"uploaded_at"`
}

type BatchItem struct {
	OriginalFilename string        `json:"original_filename"`
	RelativePath     string        `json:"relative_path,omitempty"`
	Status           string        `json:"status"`
	ErrorCode        string        `json:"error_code,omitempty"`
	ErrorMessage     string        `json:"error_message,omitempty"`
	Image            *UploadResult `json:"image,omitempty"`
}

type BatchResult struct {
	BatchID        string      `json:"batch_id"`
	TotalFiles     int         `json:"total_files"`
	SucceededFiles int         `json:"succeeded_files"`
	FailedFiles    int         `json:"failed_files"`
	Items          []BatchItem `json:"items"`
}

type Image struct {
	ID               string  `json:"id"`
	OriginalFilename string  `json:"original_filename"`
	StoredFilename   string  `json:"stored_filename"`
	URL              string  `json:"url"`
	URLPath          string  `json:"url_path"`
	MIMEType         string  `json:"mime_type"`
	Extension        string  `json:"extension"`
	FileSize         int64   `json:"file_size"`
	Width            *int    `json:"width,omitempty"`
	Height           *int    `json:"height,omitempty"`
	SHA256           *string `json:"sha256,omitempty"`
	CreatedAt        string  `json:"created_at"`
}

type ServedImage struct {
	Reader      io.ReadCloser
	ContentType string
	Size        int64
}

func NewService(db *sql.DB, cfg config.Config, backend storage.Backend) *Service {
	return &Service{db: db, cfg: cfg, storage: backend}
}

func (s *Service) Upload(ctx context.Context, userID string, fileHeader *multipart.FileHeader, relativePath string) (UploadResult, error) {
	cleanRelative, err := sanitizeRelativePath(relativePath)
	if err != nil {
		return UploadResult{}, err
	}
	_ = cleanRelative

	tempPath, size, sha, err := s.writeTemp(ctx, fileHeader)
	if err != nil {
		return UploadResult{}, err
	}
	defer func() {
		_ = os.Remove(tempPath)
	}()

	validation, err := ValidateTempFile(tempPath, fileHeader.Filename, false)
	if err != nil {
		return UploadResult{}, err
	}

	imageID := uuid.NewString()
	now := time.Now().UTC()
	storedFilename := fmt.Sprintf("%s_%s.%s", validation.SanitizedBase, imageID, validation.Extension)
	storagePath := filepath.ToSlash(filepath.Join(
		now.Format("2006"),
		now.Format("01"),
		now.Format("02"),
		storedFilename,
	))
	urlPath := "/i/" + imageID

	tempFile, err := os.Open(tempPath)
	if err != nil {
		return UploadResult{}, fmt.Errorf("open validated upload: %w", err)
	}
	defer tempFile.Close()

	stored, err := s.storage.Save(ctx, storage.Object{Path: storagePath}, tempFile)
	if err != nil {
		return UploadResult{}, fmt.Errorf("save upload: %w", err)
	}
	if stored.Size != size {
		_ = s.storage.Delete(context.Background(), stored.Path)
		return UploadResult{}, errors.New("stored object size mismatch")
	}

	createdAt := now.Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `INSERT INTO images(
		id, uploader_user_id, original_filename, stored_filename, storage_backend, storage_path,
		url_path, mime_type, extension, file_size, sha256, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		imageID, userID, fileHeader.Filename, storedFilename, s.storage.Name(), stored.Path,
		urlPath, validation.MIMEType, validation.Extension, size, sha, createdAt, createdAt)
	if err != nil {
		_ = s.storage.Delete(context.Background(), stored.Path)
		return UploadResult{}, fmt.Errorf("insert image metadata: %w", err)
	}

	return UploadResult{
		ImageID:          imageID,
		OriginalFilename: fileHeader.Filename,
		StoredFilename:   storedFilename,
		URL:              joinPublicURL(s.cfg.PublicBaseURL, urlPath),
		URLPath:          urlPath,
		FileSize:         size,
		MIMEType:         validation.MIMEType,
		UploadedAt:       createdAt,
	}, nil
}

func (s *Service) CreateBatch(ctx context.Context, userID, source string, files []*multipart.FileHeader, relativePaths []string) (BatchResult, error) {
	if len(files) == 0 {
		return BatchResult{}, uploadError("missing_file", "No files were provided.")
	}
	if s.cfg.MaxBatchFiles > 0 && len(files) > s.cfg.MaxBatchFiles {
		return BatchResult{}, uploadError("too_many_files", "Too many files in the batch.")
	}

	batchID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `INSERT INTO upload_batches(id, uploader_user_id, source, total_files, succeeded_files, failed_files, created_at)
		VALUES (?, ?, ?, ?, 0, 0, ?)`, batchID, userID, source, len(files), now)
	if err != nil {
		return BatchResult{}, fmt.Errorf("create upload batch: %w", err)
	}

	result := BatchResult{BatchID: batchID, TotalFiles: len(files), Items: make([]BatchItem, 0, len(files))}
	for index, fileHeader := range files {
		relativePath := ""
		if index < len(relativePaths) {
			relativePath = relativePaths[index]
		}
		item := BatchItem{
			OriginalFilename: fileHeader.Filename,
			RelativePath:     relativePath,
		}
		uploaded, err := s.Upload(ctx, userID, fileHeader, relativePath)
		if err != nil {
			code, message := PublicUploadError(err)
			item.Status = "failed"
			item.ErrorCode = code
			item.ErrorMessage = message
			result.FailedFiles++
			_, _ = s.db.ExecContext(ctx, `INSERT INTO upload_batch_items(id, batch_id, relative_path, original_filename, status, error_code, error_message)
				VALUES (?, ?, NULLIF(?, ''), ?, 'failed', ?, ?)`,
				uuid.NewString(), batchID, relativePath, fileHeader.Filename, code, message)
		} else {
			item.Status = "success"
			item.Image = &uploaded
			result.SucceededFiles++
			_, _ = s.db.ExecContext(ctx, `INSERT INTO upload_batch_items(id, batch_id, image_id, relative_path, original_filename, status)
				VALUES (?, ?, ?, NULLIF(?, ''), ?, 'success')`,
				uuid.NewString(), batchID, uploaded.ImageID, relativePath, fileHeader.Filename)
		}
		result.Items = append(result.Items, item)
	}
	completedAt := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.db.ExecContext(ctx, `UPDATE upload_batches SET succeeded_files = ?, failed_files = ?, completed_at = ? WHERE id = ?`,
		result.SucceededFiles, result.FailedFiles, completedAt, batchID)
	return result, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Image, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, original_filename, stored_filename, url_path, mime_type, extension, file_size, width, height, sha256, created_at
		FROM images
		WHERE uploader_user_id = ? AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanImages(rows, s.cfg.PublicBaseURL)
}

func (s *Service) Get(ctx context.Context, userID, imageID string) (Image, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, original_filename, stored_filename, url_path, mime_type, extension, file_size, width, height, sha256, created_at
		FROM images
		WHERE id = ? AND uploader_user_id = ? AND deleted_at IS NULL`, imageID, userID)
	var image Image
	err := scanImage(row, &image)
	if err != nil {
		return Image{}, err
	}
	image.URL = joinPublicURL(s.cfg.PublicBaseURL, image.URLPath)
	return image, nil
}

func (s *Service) Serve(ctx context.Context, imageID string) (ServedImage, error) {
	var storagePath, backend, mimeType string
	err := s.db.QueryRowContext(ctx, `SELECT storage_path, storage_backend, mime_type FROM images WHERE id = ? AND deleted_at IS NULL`, imageID).
		Scan(&storagePath, &backend, &mimeType)
	if err != nil {
		return ServedImage{}, err
	}
	if backend != s.storage.Name() {
		return ServedImage{}, uploadError("storage_backend_unavailable", "Storage backend is unavailable.")
	}
	if s.cfg.DefaultAccessMode != "public" {
		return ServedImage{}, uploadError("forbidden", "Image access is not public.")
	}
	reader, info, err := s.storage.Open(ctx, storagePath)
	if err != nil {
		return ServedImage{}, err
	}
	return ServedImage{Reader: reader, ContentType: mimeType, Size: info.Size}, nil
}

func (s *Service) writeTemp(ctx context.Context, fileHeader *multipart.FileHeader) (string, int64, string, error) {
	src, err := fileHeader.Open()
	if err != nil {
		return "", 0, "", fmt.Errorf("open upload part: %w", err)
	}
	defer src.Close()

	tmp, err := os.CreateTemp("", "image-host-upload-*")
	if err != nil {
		return "", 0, "", fmt.Errorf("create upload temp file: %w", err)
	}
	tmpPath := tmp.Name()
	removeTmp := true
	defer func() {
		_ = tmp.Close()
		if removeTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	limit := s.cfg.MaxUploadBytes
	if limit <= 0 {
		limit = 20 * 1024 * 1024
	}
	hasher := sha256.New()
	limited := &io.LimitedReader{R: src, N: limit + 1}
	written, err := copyWithContext(ctx, io.MultiWriter(tmp, hasher), limited)
	if err != nil {
		return "", 0, "", fmt.Errorf("write upload temp file: %w", err)
	}
	if written > limit {
		return "", 0, "", uploadError("file_too_large", "File is too large.")
	}
	removeTmp = false
	return tmpPath, written, hex.EncodeToString(hasher.Sum(nil)), nil
}

func PublicUploadError(err error) (string, string) {
	var uploadErr UploadError
	if errors.As(err, &uploadErr) {
		return uploadErr.Code, uploadErr.Message
	}
	return "upload_failed", "Upload failed."
}

func scanImages(rows *sql.Rows, publicBaseURL string) ([]Image, error) {
	var images []Image
	for rows.Next() {
		var image Image
		if err := scanImage(rows, &image); err != nil {
			return nil, err
		}
		image.URL = joinPublicURL(publicBaseURL, image.URLPath)
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return images, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanImage(row rowScanner, image *Image) error {
	return row.Scan(
		&image.ID,
		&image.OriginalFilename,
		&image.StoredFilename,
		&image.URLPath,
		&image.MIMEType,
		&image.Extension,
		&image.FileSize,
		&image.Width,
		&image.Height,
		&image.SHA256,
		&image.CreatedAt,
	)
}

func joinPublicURL(baseURL, path string) string {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return path
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + path
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func copyWithContext(ctx context.Context, w io.Writer, r io.Reader) (int64, error) {
	buf := make([]byte, 32*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		nr, er := r.Read(buf)
		if nr > 0 {
			nw, ew := w.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
			}
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				return written, nil
			}
			return written, er
		}
	}
}
