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
	UploadKind     string      `json:"upload_kind"`
	DisplayName    string      `json:"display_name,omitempty"`
	TotalFiles     int         `json:"total_files"`
	SucceededFiles int         `json:"succeeded_files"`
	FailedFiles    int         `json:"failed_files"`
	Items          []BatchItem `json:"items"`
}

type Image struct {
	ID               string  `json:"id"`
	UploaderUserID   string  `json:"uploader_user_id,omitempty"`
	UploaderUsername string  `json:"uploader_username,omitempty"`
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

type ListOptions struct {
	UserID    string
	ManageAll bool
	Uploader  string
	MIMEType  string
	FromDate  string
	ToDate    string
	Limit     int
}

type BatchOptions struct {
	UploadKind       string
	SourceFolderName string
}

type LibraryOptions struct {
	UserID     string
	ManageAll  bool
	GroupLimit int
	ImageSort  string
}

type LibraryGroup struct {
	GroupID     string  `json:"group_id"`
	GroupType   string  `json:"group_type"`
	DisplayName string  `json:"display_name"`
	CreatedAt   string  `json:"created_at"`
	Sort        string  `json:"sort"`
	Images      []Image `json:"images"`
}

type ServedImage struct {
	Reader      io.ReadCloser
	ContentType string
	Size        int64
}

type ServeMetadata struct {
	ID             string
	UploaderUserID string
	StoragePath    string
	StorageBackend string
	MIMEType       string
}

func NewService(db *sql.DB, cfg config.Config, backend storage.Backend) *Service {
	return &Service{db: db, cfg: cfg, storage: backend}
}

func (s *Service) SetPublicBaseURL(publicBaseURL string) {
	if strings.TrimSpace(publicBaseURL) != "" {
		s.cfg.PublicBaseURL = strings.TrimSpace(publicBaseURL)
	}
}

func (s *Service) Upload(ctx context.Context, userID string, fileHeader *multipart.FileHeader, relativePath string) (UploadResult, error) {
	result, err := s.upload(ctx, userID, fileHeader, relativePath)
	if err != nil {
		return UploadResult{}, err
	}
	now := result.UploadedAt
	batchID, err := s.createBatchRecord(ctx, userID, "web", "single", "", "", 1, now)
	if err != nil {
		_ = s.Delete(context.Background(), userID, result.ImageID, false)
		return UploadResult{}, fmt.Errorf("create upload batch: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO upload_batch_items(id, batch_id, image_id, relative_path, original_filename, status)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, 'success')`,
		uuid.NewString(), batchID, result.ImageID, relativePath, fileHeader.Filename)
	if err != nil {
		_ = s.Delete(context.Background(), userID, result.ImageID, false)
		return UploadResult{}, fmt.Errorf("create upload batch item: %w", err)
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE upload_batches SET succeeded_files = 1, completed_at = ? WHERE id = ?`, now, batchID)
	return result, nil
}

func (s *Service) upload(ctx context.Context, userID string, fileHeader *multipart.FileHeader, relativePath string) (UploadResult, error) {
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
	return s.CreateBatchWithOptions(ctx, userID, source, files, relativePaths, BatchOptions{})
}

func (s *Service) CreateBatchWithOptions(ctx context.Context, userID, source string, files []*multipart.FileHeader, relativePaths []string, opts BatchOptions) (BatchResult, error) {
	if len(files) == 0 {
		return BatchResult{}, uploadError("missing_file", "No files were provided.")
	}
	if s.cfg.MaxBatchFiles > 0 && len(files) > s.cfg.MaxBatchFiles {
		return BatchResult{}, uploadError("too_many_files", "Too many files in the batch.")
	}

	uploadKind := normalizeUploadKind(opts.UploadKind, len(files))
	folderName := sanitizeDisplayName(opts.SourceFolderName)
	if uploadKind == "folder" && folderName == "" {
		folderName = rootFolderName(relativePaths)
	}
	now := time.Now().UTC()
	createdAt := now.Format(time.RFC3339Nano)
	displayName := batchDisplayName(uploadKind, folderName, now)
	batchID, err := s.createBatchRecord(ctx, userID, source, uploadKind, displayName, folderName, len(files), createdAt)
	if err != nil {
		return BatchResult{}, fmt.Errorf("create upload batch: %w", err)
	}

	result := BatchResult{BatchID: batchID, UploadKind: uploadKind, DisplayName: displayName, TotalFiles: len(files), Items: make([]BatchItem, 0, len(files))}
	for index, fileHeader := range files {
		relativePath := ""
		if index < len(relativePaths) {
			relativePath = relativePaths[index]
		}
		item := BatchItem{
			OriginalFilename: fileHeader.Filename,
			RelativePath:     relativePath,
		}
		uploaded, err := s.upload(ctx, userID, fileHeader, relativePath)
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

func (s *Service) createBatchRecord(ctx context.Context, userID, source, uploadKind, displayName, folderName string, totalFiles int, createdAt string) (string, error) {
	batchID := uuid.NewString()
	_, err := s.db.ExecContext(ctx, `INSERT INTO upload_batches(id, uploader_user_id, source, upload_kind, display_name, source_folder_name, total_files, succeeded_files, failed_files, created_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, 0, 0, ?)`,
		batchID, userID, source, uploadKind, displayName, folderName, totalFiles, createdAt)
	if err != nil {
		return "", err
	}
	return batchID, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Image, error) {
	return s.ListWithOptions(ctx, ListOptions{UserID: userID})
}

func (s *Service) ListWithOptions(ctx context.Context, opts ListOptions) ([]Image, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where := []string{"i.deleted_at IS NULL"}
	args := []any{}
	if !opts.ManageAll {
		where = append(where, "i.uploader_user_id = ?")
		args = append(args, opts.UserID)
	}
	if opts.Uploader != "" {
		where = append(where, "(i.uploader_user_id = ? OR u.username = ?)")
		args = append(args, opts.Uploader, opts.Uploader)
	}
	if opts.MIMEType != "" {
		where = append(where, "i.mime_type = ?")
		args = append(args, opts.MIMEType)
	}
	if opts.FromDate != "" {
		where = append(where, "i.created_at >= ?")
		args = append(args, opts.FromDate)
	}
	if opts.ToDate != "" {
		where = append(where, "i.created_at <= ?")
		args = append(args, opts.ToDate)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.uploader_user_id, COALESCE(u.username, ''), i.original_filename, i.stored_filename, i.url_path, i.mime_type, i.extension, i.file_size, i.width, i.height, i.sha256, i.created_at
		FROM images i
		LEFT JOIN users u ON u.id = i.uploader_user_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY i.created_at DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanImages(rows, s.cfg.PublicBaseURL)
}

func (s *Service) Library(ctx context.Context, opts LibraryOptions) ([]LibraryGroup, error) {
	groupLimit := opts.GroupLimit
	if groupLimit <= 0 || groupLimit > 200 {
		groupLimit = 50
	}
	where := []string{"1 = 1"}
	args := []any{}
	if !opts.ManageAll {
		where = append(where, "b.uploader_user_id = ?")
		args = append(args, opts.UserID)
	}
	args = append(args, groupLimit)
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.upload_kind, COALESCE(b.display_name, ''), b.created_at
		FROM upload_batches b
		WHERE `+strings.Join(where, " AND ")+`
			AND EXISTS (
				SELECT 1 FROM upload_batch_items bi
				JOIN images i ON i.id = bi.image_id
				WHERE bi.batch_id = b.id AND i.deleted_at IS NULL
			)
		ORDER BY b.created_at DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := []LibraryGroup{}
	for rows.Next() {
		var group LibraryGroup
		if err := rows.Scan(&group.GroupID, &group.GroupType, &group.DisplayName, &group.CreatedAt); err != nil {
			return nil, err
		}
		if group.GroupType == "" {
			group.GroupType = "multi"
		}
		if group.DisplayName == "" {
			group.DisplayName = fallbackBatchName(group.GroupType, group.CreatedAt)
		}
		group.Sort = normalizeImageSort(opts.ImageSort, group.GroupType)
		images, err := s.libraryImages(ctx, opts, group.GroupID, group.Sort)
		if err != nil {
			return nil, err
		}
		group.Images = images
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return groups, nil
}

func (s *Service) libraryImages(ctx context.Context, opts LibraryOptions, batchID, sort string) ([]Image, error) {
	orderBy := "i.created_at DESC"
	if sort == "filename_asc" {
		orderBy = "LOWER(i.original_filename) ASC, i.created_at DESC"
	}
	where := []string{"bi.batch_id = ?", "i.deleted_at IS NULL"}
	args := []any{batchID}
	if !opts.ManageAll {
		where = append(where, "i.uploader_user_id = ?")
		args = append(args, opts.UserID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.uploader_user_id, COALESCE(u.username, ''), i.original_filename, i.stored_filename, i.url_path, i.mime_type, i.extension, i.file_size, i.width, i.height, i.sha256, i.created_at
		FROM upload_batch_items bi
		JOIN images i ON i.id = bi.image_id
		LEFT JOIN users u ON u.id = i.uploader_user_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY `+orderBy, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanImages(rows, s.cfg.PublicBaseURL)
}

func (s *Service) Get(ctx context.Context, userID, imageID string) (Image, error) {
	return s.GetForUser(ctx, userID, imageID, false)
}

func (s *Service) GetForUser(ctx context.Context, userID, imageID string, manageAll bool) (Image, error) {
	where := "i.id = ? AND i.deleted_at IS NULL"
	args := []any{imageID}
	if !manageAll {
		where += " AND i.uploader_user_id = ?"
		args = append(args, userID)
	}
	row := s.db.QueryRowContext(ctx, `SELECT i.id, i.uploader_user_id, COALESCE(u.username, ''), i.original_filename, i.stored_filename, i.url_path, i.mime_type, i.extension, i.file_size, i.width, i.height, i.sha256, i.created_at
		FROM images i
		LEFT JOIN users u ON u.id = i.uploader_user_id
		WHERE `+where, args...)
	var image Image
	err := scanImage(row, &image)
	if err != nil {
		return Image{}, err
	}
	image.URL = joinPublicURL(s.cfg.PublicBaseURL, image.URLPath)
	return image, nil
}

func (s *Service) Delete(ctx context.Context, userID, imageID string, manageAll bool) error {
	where := "id = ? AND deleted_at IS NULL"
	args := []any{imageID}
	if !manageAll {
		where += " AND uploader_user_id = ?"
		args = append(args, userID)
	}
	var storagePath, backend string
	row := s.db.QueryRowContext(ctx, `SELECT storage_path, storage_backend FROM images WHERE `+where, args...)
	if err := row.Scan(&storagePath, &backend); err != nil {
		return err
	}
	if backend != s.storage.Name() {
		return uploadError("storage_backend_unavailable", "Storage backend is unavailable.")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	args = []any{now, now, imageID}
	query := `UPDATE images SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`
	if !manageAll {
		query += ` AND uploader_user_id = ?`
		args = append(args, userID)
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	if err := s.storage.Delete(ctx, storagePath); err != nil {
		return err
	}
	return nil
}

func (s *Service) Serve(ctx context.Context, imageID string) (ServedImage, error) {
	meta, err := s.LookupForServe(ctx, imageID)
	if err != nil {
		return ServedImage{}, err
	}
	if s.cfg.DefaultAccessMode != "public" {
		return ServedImage{}, uploadError("forbidden", "Image access is not public.")
	}
	return s.OpenServed(ctx, meta)
}

func (s *Service) LookupForServe(ctx context.Context, imageID string) (ServeMetadata, error) {
	var meta ServeMetadata
	err := s.db.QueryRowContext(ctx, `SELECT id, uploader_user_id, storage_path, storage_backend, mime_type
		FROM images
		WHERE id = ? AND deleted_at IS NULL`, imageID).
		Scan(&meta.ID, &meta.UploaderUserID, &meta.StoragePath, &meta.StorageBackend, &meta.MIMEType)
	if err != nil {
		return ServeMetadata{}, err
	}
	return meta, nil
}

func (s *Service) OpenServed(ctx context.Context, meta ServeMetadata) (ServedImage, error) {
	if meta.StorageBackend != s.storage.Name() {
		return ServedImage{}, uploadError("storage_backend_unavailable", "Storage backend is unavailable.")
	}
	reader, info, err := s.storage.Open(ctx, meta.StoragePath)
	if err != nil {
		return ServedImage{}, err
	}
	return ServedImage{Reader: reader, ContentType: meta.MIMEType, Size: info.Size}, nil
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
	return "storage_write_failed", "File could not be stored."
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
		&image.UploaderUserID,
		&image.UploaderUsername,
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

func normalizeUploadKind(kind string, fileCount int) string {
	switch strings.TrimSpace(kind) {
	case "single", "multi", "folder":
		return kind
	default:
		if fileCount == 1 {
			return "single"
		}
		return "multi"
	}
}

func rootFolderName(relativePaths []string) string {
	for _, relativePath := range relativePaths {
		clean, err := sanitizeRelativePath(relativePath)
		if err != nil || clean == "" {
			continue
		}
		parts := strings.Split(clean, "/")
		if len(parts) > 1 {
			if folder := sanitizeDisplayName(parts[0]); folder != "" {
				return folder
			}
		}
	}
	return "folder"
}

func batchDisplayName(kind, folderName string, createdAt time.Time) string {
	if kind != "folder" {
		return ""
	}
	if folderName == "" {
		folderName = "folder"
	}
	return folderName + "-" + createdAt.Format("20060102150405")
}

func timestampSuffix(createdAt string) string {
	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return ""
	}
	return parsed.Format("20060102150405")
}

func fallbackBatchName(kind, createdAt string) string {
	suffix := timestampSuffix(createdAt)
	if suffix == "" {
		suffix = "upload"
	}
	if kind == "single" {
		return "Upload-" + suffix
	}
	if kind == "folder" {
		return "Folder-" + suffix
	}
	return "Batch-" + suffix
}

func normalizeImageSort(sort, groupType string) string {
	if sort == "filename_asc" {
		return "filename_asc"
	}
	if groupType == "folder" {
		return "filename_asc"
	}
	return "created_desc"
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
