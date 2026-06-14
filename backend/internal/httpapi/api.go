package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/accesscontrol"
	"image-host/backend/internal/auth"
	"image-host/backend/internal/blocklist"
	"image-host/backend/internal/config"
	"image-host/backend/internal/images"
	"image-host/backend/internal/logging"
	"image-host/backend/internal/middleware"
	"image-host/backend/internal/ratelimit"
	"image-host/backend/internal/rbac"
	"image-host/backend/internal/settings"
	"image-host/backend/internal/storage"
)

type Dependencies struct {
	DB     *sql.DB
	Config config.Config
	Logger *logging.Logger
}

type API struct {
	db       *sql.DB
	cfg      config.Config
	logger   *logging.Logger
	authSvc  *auth.Service
	images   *images.Service
	settings *settings.Service
	limiter  *ratelimit.Limiter
	blocker  *blocklist.Matcher
}

func New(deps Dependencies) *API {
	api := &API{
		db:       deps.DB,
		cfg:      deps.Config,
		logger:   deps.Logger,
		authSvc:  auth.NewService(deps.DB, deps.Config.PublicBaseURL, deps.Config.SigningSecret),
		images:   images.NewService(deps.DB, deps.Config, storage.NewLocalFS(deps.Config.UploadPath)),
		settings: settings.NewService(deps.DB, deps.Config),
		limiter:  ratelimit.New(),
		blocker:  blocklist.NewMatcher(deps.DB),
	}
	if err := api.blocker.Refresh(context.Background()); err != nil {
		api.logger.App().Printf("blocklist refresh failed: %v", err)
	}
	if current, err := api.settings.Access(context.Background()); err == nil {
		api.authSvc.SetPublicBaseURL(current.PublicBaseURL)
		api.images.SetPublicBaseURL(current.PublicBaseURL)
	} else {
		api.logger.App().Printf("settings preload failed: %v", err)
	}
	return api
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", a.health)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/me", a.me)
	mux.HandleFunc("POST /api/v1/upload", a.upload)
	mux.HandleFunc("POST /api/v1/upload/batch", a.uploadBatch)
	mux.HandleFunc("POST /api/v1/tokens", a.createToken)
	mux.HandleFunc("GET /api/v1/tokens", a.listTokens)
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", a.deleteToken)
	mux.HandleFunc("GET /api/v1/images", a.listImages)
	mux.HandleFunc("GET /api/v1/library", a.library)
	mux.HandleFunc("GET /api/v1/images/{id}", a.getImage)
	mux.HandleFunc("DELETE /api/v1/images/{id}", a.deleteImage)
	mux.HandleFunc("POST /api/v1/images/{id}/signed-url", a.createSignedURL)
	mux.HandleFunc("GET /api/v1/admin/users", a.adminListUsers)
	mux.HandleFunc("POST /api/v1/admin/users", a.adminCreateUser)
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}", a.adminUpdateUser)
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-password", a.adminResetPassword)
	mux.HandleFunc("GET /api/v1/admin/images", a.adminListImages)
	mux.HandleFunc("DELETE /api/v1/admin/images/{id}", a.adminDeleteImage)
	mux.HandleFunc("GET /api/v1/admin/settings", a.adminGetSettings)
	mux.HandleFunc("PATCH /api/v1/admin/settings", a.adminPatchSettings)
	mux.HandleFunc("GET /api/v1/admin/allowed-domains", a.adminListAllowedDomains)
	mux.HandleFunc("POST /api/v1/admin/allowed-domains", a.adminCreateAllowedDomain)
	mux.HandleFunc("PATCH /api/v1/admin/allowed-domains/{id}", a.adminUpdateAllowedDomain)
	mux.HandleFunc("DELETE /api/v1/admin/allowed-domains/{id}", a.adminDeleteAllowedDomain)
	mux.HandleFunc("GET /api/v1/admin/block-rules", a.adminListBlockRules)
	mux.HandleFunc("POST /api/v1/admin/block-rules", a.adminCreateBlockRule)
	mux.HandleFunc("PATCH /api/v1/admin/block-rules/{id}", a.adminUpdateBlockRule)
	mux.HandleFunc("DELETE /api/v1/admin/block-rules/{id}", a.adminDeleteBlockRule)
	mux.HandleFunc("GET /api/v1/admin/logs", a.adminLogs)
	mux.HandleFunc("GET /api/v1/admin/audit-logs", a.adminAuditLogs)
	mux.HandleFunc("GET /i/{id}", a.serveImage)
	mux.HandleFunc("HEAD /i/{id}", a.serveImage)

	return middleware.Chain(
		mux,
		middleware.RequestID,
		middleware.Recover(a.logger, a.writeError),
		middleware.SecurityHeaders,
		middleware.Authenticate(a.authSvc),
		middleware.CSRF(a.writeError),
	)
}

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesUpload)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes+1024*1024)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid multipart upload.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	fileHeader, err := singleFile(r.MultipartForm)
	if err != nil {
		code, message := images.PublicUploadError(err)
		a.writeError(w, r, http.StatusBadRequest, code, message)
		return
	}
	result, err := a.images.Upload(r.Context(), user.ID, fileHeader, firstValue(r.MultipartForm, "relative_path"))
	if err != nil {
		code, message := images.PublicUploadError(err)
		a.logger.App().Printf("upload failed request_id=%s user_id=%s code=%s err=%v", middleware.RequestIDFromContext(r.Context()), user.ID, code, err)
		a.writeError(w, r, uploadHTTPStatus(code), code, message)
		return
	}
	a.audit(r, &user.ID, "image.upload_success", "image", result.ImageID, "{}")
	a.writeJSON(w, r, http.StatusOK, result)
}

func (a *API) uploadBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesUpload)
	if !ok {
		return
	}
	maxBody := a.cfg.MaxUploadBytes*int64(max(a.cfg.MaxBatchFiles, 1)) + 1024*1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid multipart upload.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	files := batchFiles(r.MultipartForm)
	relativePaths := values(r.MultipartForm, "relative_path")
	if len(relativePaths) == 0 {
		relativePaths = values(r.MultipartForm, "relative_paths")
	}
	result, err := a.images.CreateBatchWithOptions(r.Context(), user.ID, "web", files, relativePaths, images.BatchOptions{
		UploadKind:       firstValue(r.MultipartForm, "upload_kind"),
		SourceFolderName: firstValue(r.MultipartForm, "source_folder_name"),
	})
	if err != nil {
		code, message := images.PublicUploadError(err)
		a.writeError(w, r, uploadHTTPStatus(code), code, message)
		return
	}
	a.audit(r, &user.ID, "image.upload_batch", "upload_batch", result.BatchID, "{}")
	a.writeJSON(w, r, http.StatusOK, result)
}

func (a *API) listImages(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesViewOwn)
	if !ok {
		return
	}
	result, err := a.images.ListWithOptions(r.Context(), images.ListOptions{
		UserID:    user.ID,
		ManageAll: rbac.HasPermission(user.Role, rbac.ImagesManageAll),
		Uploader:  r.URL.Query().Get("uploader"),
		MIMEType:  r.URL.Query().Get("mime_type"),
		FromDate:  r.URL.Query().Get("from"),
		ToDate:    r.URL.Query().Get("to"),
		Limit:     parseLimit(r.URL.Query().Get("limit"), 200, 500),
	})
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"images": result})
}

func (a *API) library(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesViewOwn)
	if !ok {
		return
	}
	result, err := a.images.Library(r.Context(), images.LibraryOptions{
		UserID:          user.ID,
		ManageAll:       rbac.HasPermission(user.Role, rbac.ImagesManageAll),
		GroupLimit:      parseLimit(r.URL.Query().Get("limit"), 50, 200),
		GroupScale:      r.URL.Query().Get("group_scale"),
		FolderImageSort: r.URL.Query().Get("folder_image_sort"),
	})
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"buckets": result})
}

func (a *API) getImage(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesViewOwn)
	if !ok {
		return
	}
	image, err := a.images.GetForUser(r.Context(), user.ID, r.PathValue("id"), rbac.HasPermission(user.Role, rbac.ImagesManageAll))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "Image not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, image)
}

func (a *API) createSignedURL(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesViewOwn)
	if !ok {
		return
	}
	imageID := r.PathValue("id")
	manageAll := rbac.HasPermission(user.Role, rbac.ImagesManageAll)
	if _, err := a.images.GetForUser(r.Context(), user.ID, imageID, manageAll); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "Image not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	var req struct {
		Minutes int    `json:"minutes"`
		Expires string `json:"expires"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	expires := time.Now().UTC().Add(time.Hour)
	if req.Minutes > 0 {
		expires = time.Now().UTC().Add(time.Duration(req.Minutes) * time.Minute)
	}
	if req.Expires != "" {
		parsed, err := strconv.ParseInt(req.Expires, 10, 64)
		if err != nil {
			a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid expiration.")
			return
		}
		expires = time.Unix(parsed, 0).UTC()
	}
	systemSettings, err := a.settings.Access(r.Context())
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "database_error", "Database error.")
		return
	}
	url, err := a.authSvc.SignedImageURLForBase(systemSettings.PublicBaseURL, imageID, expires)
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	a.audit(r, &user.ID, "image.signed_url_create", "image", imageID, `{"expires":`+quoteJSON(expires.Format(time.RFC3339))+`}`)
	a.writeJSON(w, r, http.StatusCreated, map[string]any{
		"url":        url,
		"expires_at": expires.Format(time.RFC3339),
	})
}

func (a *API) deleteImage(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesDeleteOwn)
	if !ok {
		return
	}
	manageAll := rbac.HasPermission(user.Role, rbac.ImagesManageAll)
	imageID := r.PathValue("id")
	if err := a.images.Delete(r.Context(), user.ID, imageID, manageAll); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "Image not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.audit(r, &user.ID, "image.delete", "image", imageID, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) serveImage(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("id")
	if a.writeBlockedResponse(w, r) {
		return
	}

	meta, err := a.images.LookupForServe(r.Context(), imageID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		code, _ := images.PublicUploadError(err)
		if code == "forbidden" {
			http.NotFound(w, r)
			return
		}
		a.logger.App().Printf("image serve failed request_id=%s image_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), r.PathValue("id"), err)
		http.NotFound(w, r)
		return
	}

	accessSettings, err := a.settings.Access(r.Context())
	if err != nil {
		a.logger.App().Printf("settings read failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
		http.NotFound(w, r)
		return
	}
	user := middleware.UserFromRequest(r)
	if accessSettings.GlobalAccessMode == "private" && !a.canServePrivateImage(r, user, meta) {
		http.NotFound(w, r)
		return
	}
	refererOK, err := accesscontrol.RefererAllowed(r.Context(), a.db, r.Header.Get("Referer"), accessSettings.NoRefererBehavior)
	if err != nil {
		a.logger.App().Printf("referer check failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
		http.NotFound(w, r)
		return
	}
	if !refererOK {
		http.NotFound(w, r)
		return
	}
	if user == nil && !a.limiter.Allow(auth.ClientIP(r), accessSettings.AnonymousRateLimit, time.Duration(accessSettings.AnonymousRateWindow)*time.Second) {
		a.writeError(w, r, http.StatusTooManyRequests, "rate_limited", "Rate limit exceeded.")
		return
	}

	served, err := a.images.OpenServed(r.Context(), meta)
	if err != nil {
		a.logger.App().Printf("image open failed request_id=%s image_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), imageID, err)
		http.NotFound(w, r)
		return
	}
	defer served.Reader.Close()

	w.Header().Set("Content-Type", served.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(served.Size, 10))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		a.writeAccessLog(r, imageID, accessSettings)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, served.Reader)
	a.writeAccessLog(r, imageID, accessSettings)
}

func (a *API) writeBlockedResponse(w http.ResponseWriter, r *http.Request) bool {
	match, ok := a.blocker.Match(blocklist.Request{
		SourceIP:  auth.ClientIP(r),
		Host:      r.Host,
		Referer:   r.Header.Get("Referer"),
		UserAgent: r.UserAgent(),
		Path:      r.URL.Path,
		Method:    r.Method,
	})
	if !ok {
		return false
	}
	accessSettings, err := a.settings.Access(r.Context())
	if err != nil {
		a.logger.App().Printf("settings read failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
		accessSettings.BlockResponseMode = "404"
	}
	behavior := accessSettings.BlockResponseMode
	status := http.StatusNotFound
	if behavior == "403" {
		status = http.StatusForbidden
	} else if behavior == "301" {
		if accessSettings.BlockRedirectURL != "" {
			a.writeBlockedLog(r, match, behavior)
			http.Redirect(w, r, accessSettings.BlockRedirectURL, http.StatusMovedPermanently)
			return true
		}
		a.logger.App().Printf("block_response_mode=301 without block_redirect_url; falling back to 404 request_id=%s", middleware.RequestIDFromContext(r.Context()))
		behavior = "404"
	}
	a.writeBlockedLog(r, match, behavior)
	if status == http.StatusForbidden {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
	} else {
		http.NotFound(w, r)
	}
	return true
}

func (a *API) writeBlockedLog(r *http.Request, match blocklist.Match, behavior string) {
	err := a.logger.JSONL("blocked", map[string]any{
		"timestamp":          time.Now().UTC().Format(time.RFC3339Nano),
		"source_ip":          auth.ClientIP(r),
		"method":             r.Method,
		"path":               r.URL.Path,
		"user_agent":         r.UserAgent(),
		"referer":            r.Header.Get("Referer"),
		"matched_rule_id":    match.Rule.ID,
		"matched_rule_type":  match.Rule.Type,
		"matched_rule_value": match.Rule.Value,
		"response_behavior":  behavior,
	})
	if err != nil {
		a.logger.App().Printf("blocked log write failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
	}
}

func (a *API) writeAccessLog(r *http.Request, imageID string, accessSettings settings.AccessSettings) {
	if !accessSettings.AccessLogEnabled {
		return
	}
	err := a.logger.JSONL("access", map[string]any{
		"timestamp":  time.Now().UTC().Format(time.RFC3339Nano),
		"source_ip":  auth.ClientIP(r),
		"method":     r.Method,
		"path":       r.URL.Path,
		"image_id":   imageID,
		"user_agent": r.UserAgent(),
		"referer":    r.Header.Get("Referer"),
		"status":     http.StatusOK,
	})
	if err != nil {
		a.logger.App().Printf("access log write failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
	}
}

func (a *API) canServePrivateImage(r *http.Request, user *auth.User, meta images.ServeMetadata) bool {
	if user != nil {
		if rbac.HasPermission(user.Role, rbac.ImagesManageAll) {
			return true
		}
		if rbac.HasPermission(user.Role, rbac.ImagesViewOwn) && user.ID == meta.UploaderUserID {
			return true
		}
	}
	return a.authSvc.VerifySignedImageURL(meta.ID, r.URL.Query().Get("expires"), r.URL.Query().Get("sig"), time.Now().UTC())
}

func (a *API) requirePermission(w http.ResponseWriter, r *http.Request, permission string) (*auth.User, bool) {
	user := middleware.UserFromRequest(r)
	if user == nil {
		a.writeError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return nil, false
	}
	if rbac.HasPermission(user.Role, permission) {
		return user, true
	}
	a.writeError(w, r, http.StatusForbidden, "forbidden", "Permission denied.")
	return nil, false
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	a.writeJSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromRequest(r)
	if user == nil {
		a.writeJSON(w, r, http.StatusOK, map[string]any{
			"authenticated":  false,
			"user":           nil,
			"default_locale": a.cfg.DefaultLocale,
		})
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated":  true,
		"user":           user,
		"permissions":    rbac.Permissions(user.Role),
		"default_locale": a.cfg.DefaultLocale,
	})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}

	user, passwordHash, err := a.userByUsername(req.Username)
	if err != nil {
		a.audit(r, nil, "auth.login_failed", "user", "", auth.AuditMetadata(req.Username, false))
		a.logger.Auth().Printf("login failed request_id=%s username=%q", middleware.RequestIDFromContext(r.Context()), req.Username)
		a.writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid username or password.")
		return
	}
	ok, err := auth.VerifyPassword(req.Password, passwordHash)
	if err != nil || !ok || user.Status != "active" || user.Role == string(rbac.Disabled) {
		a.audit(r, &user.ID, "auth.login_failed", "user", user.ID, auth.AuditMetadata(req.Username, false))
		a.logger.Auth().Printf("login failed request_id=%s username=%q", middleware.RequestIDFromContext(r.Context()), req.Username)
		a.writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid username or password.")
		return
	}

	token, expires, err := a.authSvc.CreateSession(user.ID, r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	http.SetCookie(w, a.authSvc.Cookie(token, expires))
	csrfCookie, _, err := a.authSvc.NewCSRFCookie(expires)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "database_error", "Server error.")
		return
	}
	http.SetCookie(w, csrfCookie)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = a.db.Exec(`UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, now, now, user.ID)
	a.audit(r, &user.ID, "auth.login_success", "user", user.ID, auth.AuditMetadata(req.Username, true))
	a.logger.Auth().Printf("login success request_id=%s user_id=%s", middleware.RequestIDFromContext(r.Context()), user.ID)

	a.writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated":  true,
		"user":           user,
		"permissions":    rbac.Permissions(user.Role),
		"default_locale": a.cfg.DefaultLocale,
	})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err == nil {
		_ = a.authSvc.DeleteSession(cookie.Value)
	}
	http.SetCookie(w, a.authSvc.ExpiredCookie())
	http.SetCookie(w, a.authSvc.ExpiredCSRFCookie())
	if user := middleware.UserFromRequest(r); user != nil {
		a.audit(r, &user.ID, "auth.logout", "user", user.ID, "{}")
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) userByUsername(username string) (auth.User, string, error) {
	row := a.db.QueryRow(`SELECT id, username, display_name, email, password_hash, role, status, locale FROM users WHERE username = ?`, username)
	var user auth.User
	var passwordHash string
	err := row.Scan(&user.ID, &user.Username, &user.DisplayName, &user.Email, &passwordHash, &user.Role, &user.Status, &user.Locale)
	return user, passwordHash, err
}

func (a *API) audit(r *http.Request, actor *string, action, targetType, targetID, metadata string) {
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	actorIP := auth.ClientIP(r)
	_, err := a.db.Exec(`INSERT INTO audit_logs(id, timestamp, actor_user_id, actor_ip, action, target_type, target_id, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), timestamp, actor, actorIP, action, targetType, targetID, metadata)
	if err != nil {
		a.logger.App().Printf("audit write failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
	}
	if err := a.logger.JSONL("audit", map[string]any{
		"timestamp":     timestamp,
		"actor_user_id": actor,
		"actor_ip":      actorIP,
		"action":        action,
		"target_type":   targetType,
		"target_id":     targetID,
		"metadata_json": metadata,
	}); err != nil {
		a.logger.App().Printf("audit log file write failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
	}
}

func singleFile(form *multipart.Form) (*multipart.FileHeader, error) {
	if form == nil || len(form.File) == 0 {
		return nil, images.UploadError{Code: "missing_file", Message: "No file was provided."}
	}
	for _, key := range []string{"file", "files"} {
		if headers := form.File[key]; len(headers) > 0 {
			return headers[0], nil
		}
	}
	keys := make([]string, 0, len(form.File))
	for key := range form.File {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if len(form.File[key]) > 0 {
			return form.File[key][0], nil
		}
	}
	return nil, images.UploadError{Code: "missing_file", Message: "No file was provided."}
}

func batchFiles(form *multipart.Form) []*multipart.FileHeader {
	if form == nil {
		return nil
	}
	files := make([]*multipart.FileHeader, 0)
	seen := map[*multipart.FileHeader]bool{}
	for _, key := range []string{"files", "file"} {
		for _, header := range form.File[key] {
			files = append(files, header)
			seen[header] = true
		}
	}
	keys := make([]string, 0, len(form.File))
	for key := range form.File {
		if key != "files" && key != "file" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, header := range form.File[key] {
			if !seen[header] {
				files = append(files, header)
			}
		}
	}
	return files
}

func firstValue(form *multipart.Form, key string) string {
	items := values(form, key)
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func values(form *multipart.Form, key string) []string {
	if form == nil || form.Value == nil {
		return nil
	}
	return form.Value[key]
}

func uploadHTTPStatus(code string) int {
	switch code {
	case "missing_file", "invalid_filename", "invalid_relative_path", "invalid_upload_type", "executable_rejected", "svg_disabled", "svg_sanitization_failed", "file_too_large", "too_many_files":
		return http.StatusBadRequest
	case "forbidden":
		return http.StatusForbidden
	case "storage_write_failed":
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func (a *API) writeJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data":       data,
		"request_id": middleware.RequestIDFromContext(r.Context()),
	})
}

func (a *API) writeError(w http.ResponseWriter, r *http.Request, status int, code string, message string) {
	code, message = publicError(code, message)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
		"request_id": middleware.RequestIDFromContext(r.Context()),
	})
}

func publicError(code string, message string) (string, string) {
	switch code {
	case "internal_error":
		return "database_error", "Server error."
	case "upload_failed":
		return "storage_write_failed", "File could not be stored."
	default:
		return code, message
	}
}
