package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/rbac"
)

type tokenResponse struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
}

func (a *API) createToken(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.TokensManageSelf)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Token name is required.")
		return
	}
	token, err := auth.NewAPIToken()
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = a.db.ExecContext(r.Context(), `INSERT INTO api_tokens(id, user_id, name, token_hash, created_at)
		VALUES (?, ?, ?, ?, ?)`, id, user.ID, name, a.authSvc.HashToken(token), now)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.audit(r, &user.ID, "api_token.create", "api_token", id, `{"name":`+quoteJSON(name)+`}`)
	a.writeJSON(w, r, http.StatusCreated, map[string]any{
		"token": token,
		"item":  tokenResponse{ID: id, Name: name, CreatedAt: now},
	})
}

func (a *API) listTokens(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.ImagesViewOwn)
	if !ok {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT id, name, created_at, last_used_at
		FROM api_tokens
		WHERE user_id = ? AND revoked_at IS NULL
		ORDER BY created_at DESC`, user.ID)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	defer rows.Close()
	items := []tokenResponse{}
	for rows.Next() {
		var item tokenResponse
		if err := rows.Scan(&item.ID, &item.Name, &item.CreatedAt, &item.LastUsedAt); err != nil {
			a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"tokens": items})
}

func (a *API) deleteToken(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePermission(w, r, rbac.TokensManageSelf)
	if !ok {
		return
	}
	id := r.PathValue("id")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := a.db.ExecContext(r.Context(), `UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, now, id, user.ID)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	if affected == 0 {
		a.writeError(w, r, http.StatusNotFound, "not_found", "Token not found.")
		return
	}
	a.audit(r, &user.ID, "api_token.delete", "api_token", id, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func quoteJSON(value string) string {
	bytes, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(bytes)
}
