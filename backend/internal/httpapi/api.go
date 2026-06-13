package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/config"
	"image-host/backend/internal/logging"
	"image-host/backend/internal/middleware"
	"image-host/backend/internal/rbac"
)

type Dependencies struct {
	DB     *sql.DB
	Config config.Config
	Logger *logging.Logger
}

type API struct {
	db      *sql.DB
	cfg     config.Config
	logger  *logging.Logger
	authSvc *auth.Service
}

func New(deps Dependencies) *API {
	return &API{
		db:      deps.DB,
		cfg:     deps.Config,
		logger:  deps.Logger,
		authSvc: auth.NewService(deps.DB, deps.Config.PublicBaseURL, deps.Config.SigningSecret),
	}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", a.health)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/me", a.me)

	return middleware.Chain(
		mux,
		middleware.RequestID,
		middleware.Recover(a.logger, a.writeError),
		middleware.SecurityHeaders,
		middleware.Authenticate(a.authSvc),
	)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	a.writeJSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromRequest(r)
	if user == nil {
		a.writeJSON(w, r, http.StatusOK, auth.PublicUser(nil))
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          user,
		"permissions":   rbac.Permissions(user.Role),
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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = a.db.Exec(`UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, now, now, user.ID)
	a.audit(r, &user.ID, "auth.login_success", "user", user.ID, auth.AuditMetadata(req.Username, true))
	a.logger.Auth().Printf("login success request_id=%s user_id=%s", middleware.RequestIDFromContext(r.Context()), user.ID)

	a.writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          user,
		"permissions":   rbac.Permissions(user.Role),
	})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err == nil {
		_ = a.authSvc.DeleteSession(cookie.Value)
	}
	http.SetCookie(w, a.authSvc.ExpiredCookie())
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
	_, err := a.db.Exec(`INSERT INTO audit_logs(id, timestamp, actor_user_id, actor_ip, action, target_type, target_id, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), time.Now().UTC().Format(time.RFC3339Nano), actor, auth.ClientIP(r), action, targetType, targetID, metadata)
	if err != nil {
		a.logger.App().Printf("audit write failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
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
