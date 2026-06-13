package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/images"
	"image-host/backend/internal/rbac"
)

type adminUser struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	Email       *string `json:"email,omitempty"`
	Role        string  `json:"role"`
	Status      string  `json:"status"`
	Locale      *string `json:"locale,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	LastLoginAt *string `json:"last_login_at,omitempty"`
}

func (a *API) adminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.UsersUpdate); !ok {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT id, username, display_name, email, role, status, locale, created_at, updated_at, last_login_at
		FROM users
		ORDER BY created_at DESC`)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	defer rows.Close()
	users := []adminUser{}
	for rows.Next() {
		var user adminUser
		if err := rows.Scan(&user.ID, &user.Username, &user.DisplayName, &user.Email, &user.Role, &user.Status, &user.Locale, &user.CreatedAt, &user.UpdatedAt, &user.LastLoginAt); err != nil {
			a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
			return
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"users": users})
}

func (a *API) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.UsersCreate)
	if !ok {
		return
	}
	var req struct {
		Username    string  `json:"username"`
		DisplayName string  `json:"display_name"`
		Email       *string `json:"email"`
		Password    string  `json:"password"`
		Role        string  `json:"role"`
		Status      string  `json:"status"`
		Locale      *string `json:"locale"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if req.Role == "" {
		req.Role = string(rbac.Uploader)
	}
	if req.Status == "" {
		req.Status = "active"
	}
	if req.Username == "" || req.Password == "" || !rbac.ValidRole(req.Role) || !rbac.ValidStatus(req.Status) {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid user data.")
		return
	}
	if req.Role == string(rbac.SuperAdmin) && !rbac.HasPermission(actor.Role, rbac.UsersManageSuperAdmin) {
		a.writeError(w, r, http.StatusForbidden, "forbidden", "Permission denied.")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = a.db.ExecContext(r.Context(), `INSERT INTO users(id, username, display_name, email, password_hash, role, status, locale, created_at, updated_at)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		id, req.Username, req.DisplayName, cleanString(req.Email), hash, req.Role, req.Status, cleanString(req.Locale), now, now)
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "User could not be created.")
		return
	}
	a.audit(r, &actor.ID, "user.create", "user", id, `{"username":`+quoteJSON(req.Username)+`,"role":`+quoteJSON(req.Role)+`,"status":`+quoteJSON(req.Status)+`}`)
	a.writeJSON(w, r, http.StatusCreated, map[string]any{"id": id})
}

func (a *API) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.UsersUpdate)
	if !ok {
		return
	}
	targetID := r.PathValue("id")
	var req struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
		Role        *string `json:"role"`
		Status      *string `json:"status"`
		Locale      *string `json:"locale"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	defer tx.Rollback()

	var currentRole, currentStatus string
	if err := tx.QueryRowContext(r.Context(), `SELECT role, status FROM users WHERE id = ?`, targetID).Scan(&currentRole, &currentStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "User not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	managesSuperAdmin := rbac.HasPermission(actor.Role, rbac.UsersManageSuperAdmin)
	if currentRole == string(rbac.SuperAdmin) && !managesSuperAdmin {
		a.writeError(w, r, http.StatusForbidden, "forbidden", "Permission denied.")
		return
	}
	nextRole := currentRole
	nextStatus := currentStatus
	if req.Role != nil {
		nextRole = strings.TrimSpace(*req.Role)
		if !rbac.ValidRole(nextRole) {
			a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid role.")
			return
		}
		if nextRole == string(rbac.SuperAdmin) && !managesSuperAdmin {
			a.writeError(w, r, http.StatusForbidden, "forbidden", "Permission denied.")
			return
		}
	}
	if req.Status != nil {
		nextStatus = strings.TrimSpace(*req.Status)
		if !rbac.ValidStatus(nextStatus) {
			a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid status.")
			return
		}
	}
	if currentRole == string(rbac.SuperAdmin) && (nextRole != string(rbac.SuperAdmin) || nextStatus == "disabled") {
		if err := ensureAnotherActiveSuperAdmin(r.Context(), tx, targetID); err != nil {
			a.writeError(w, r, http.StatusBadRequest, "last_super_admin", "The final Super Admin cannot be disabled or demoted.")
			return
		}
	}

	sets := []string{"updated_at = ?"}
	args := []any{time.Now().UTC().Format(time.RFC3339Nano)}
	if req.DisplayName != nil {
		sets = append(sets, "display_name = ?")
		args = append(args, strings.TrimSpace(*req.DisplayName))
	}
	if req.Email != nil {
		sets = append(sets, "email = NULLIF(?, '')")
		args = append(args, strings.TrimSpace(*req.Email))
	}
	if req.Role != nil {
		sets = append(sets, "role = ?")
		args = append(args, nextRole)
	}
	if req.Status != nil {
		sets = append(sets, "status = ?")
		args = append(args, nextStatus)
	}
	if req.Locale != nil {
		sets = append(sets, "locale = NULLIF(?, '')")
		args = append(args, strings.TrimSpace(*req.Locale))
	}
	args = append(args, targetID)
	if _, err := tx.ExecContext(r.Context(), `UPDATE users SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	if err := tx.Commit(); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	if currentRole != nextRole {
		a.audit(r, &actor.ID, "user.role_change", "user", targetID, `{"from":`+quoteJSON(currentRole)+`,"to":`+quoteJSON(nextRole)+`}`)
	}
	if currentStatus != nextStatus && nextStatus == "disabled" {
		a.audit(r, &actor.ID, "user.disable", "user", targetID, `{"from":`+quoteJSON(currentStatus)+`,"to":`+quoteJSON(nextStatus)+`}`)
	}
	a.audit(r, &actor.ID, "user.update", "user", targetID, `{"role":`+quoteJSON(nextRole)+`,"status":`+quoteJSON(nextStatus)+`}`)
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminResetPassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.UsersUpdate)
	if !ok {
		return
	}
	targetID := r.PathValue("id")
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Password == "" {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	var targetRole string
	if err := a.db.QueryRowContext(r.Context(), `SELECT role FROM users WHERE id = ?`, targetID).Scan(&targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "User not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	if targetRole == string(rbac.SuperAdmin) && !rbac.HasPermission(actor.Role, rbac.UsersManageSuperAdmin) {
		a.writeError(w, r, http.StatusForbidden, "forbidden", "Permission denied.")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = a.db.ExecContext(r.Context(), `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, hash, now, targetID)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.audit(r, &actor.ID, "user.reset_password", "user", targetID, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminListImages(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesManageAll)
	if !ok {
		return
	}
	result, err := a.images.ListWithOptions(r.Context(), images.ListOptions{
		UserID:    user.ID,
		ManageAll: true,
		Uploader:  r.URL.Query().Get("uploader"),
		MIMEType:  r.URL.Query().Get("mime_type"),
		FromDate:  r.URL.Query().Get("from"),
		ToDate:    r.URL.Query().Get("to"),
	})
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"images": result})
}

func (a *API) adminDeleteImage(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesManageAll)
	if !ok {
		return
	}
	imageID := r.PathValue("id")
	if err := a.images.Delete(r.Context(), user.ID, imageID, true); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.writeError(w, r, http.StatusNotFound, "not_found", "Image not found.")
			return
		}
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.audit(r, &user.ID, "image.delete", "image", imageID, `{"scope":"admin"}`)
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminAuditLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.AuditView); !ok {
		return
	}
	limit := parseLimit(r.URL.Query().Get("limit"), 100, 500)
	where := []string{"1 = 1"}
	args := []any{}
	if actor := strings.TrimSpace(r.URL.Query().Get("actor")); actor != "" {
		where = append(where, "actor_user_id = ?")
		args = append(args, actor)
	}
	if action := strings.TrimSpace(r.URL.Query().Get("action")); action != "" {
		where = append(where, "action = ?")
		args = append(args, action)
	}
	args = append(args, limit)
	rows, err := a.db.QueryContext(r.Context(), `SELECT id, timestamp, actor_user_id, actor_ip, action, target_type, target_id, metadata_json
		FROM audit_logs
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY timestamp DESC
		LIMIT ?`, args...)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, timestamp, action string
		var actorID, actorIP, targetType, targetID, metadata *string
		if err := rows.Scan(&id, &timestamp, &actorID, &actorIP, &action, &targetType, &targetID, &metadata); err != nil {
			a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
			return
		}
		items = append(items, map[string]any{
			"id":            id,
			"timestamp":     timestamp,
			"actor_user_id": actorID,
			"actor_ip":      actorIP,
			"action":        action,
			"target_type":   targetType,
			"target_id":     targetID,
			"metadata_json": metadata,
		})
	}
	if err := rows.Err(); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"logs": items})
}

func ensureAnotherActiveSuperAdmin(ctx context.Context, tx *sql.Tx, targetID string) error {
	var count int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id != ? AND role = 'super_admin' AND status = 'active'`, targetID).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("last super admin")
	}
	return nil
}

func cleanString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func parseLimit(raw string, fallback, maxValue int) int {
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
