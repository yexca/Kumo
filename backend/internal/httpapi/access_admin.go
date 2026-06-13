package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/accesscontrol"
	"image-host/backend/internal/rbac"
	"image-host/backend/internal/settings"
)

func (a *API) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.SettingsManage); !ok {
		return
	}
	access, err := a.settings.Access(r.Context())
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, access)
}

func (a *API) adminPatchSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.SettingsManage)
	if !ok {
		return
	}
	current, err := a.settings.Access(r.Context())
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	var req struct {
		PublicBaseURL             *string                           `json:"public_base_url"`
		GlobalAccessMode          *string                           `json:"global_access_mode"`
		RegistrationEnabled       *bool                             `json:"registration_enabled"`
		AnonymousRateLimit        *int                              `json:"anonymous_rate_limit"`
		AnonymousRateWindow       *int                              `json:"anonymous_rate_window"`
		RateLimitExceededBehavior *string                           `json:"rate_limit_exceeded_behavior"`
		NoRefererBehavior         *string                           `json:"no_referer_behavior"`
		BlockResponseMode         *string                           `json:"block_response_mode"`
		BlockRedirectURL          *string                           `json:"block_redirect_url"`
		ImageProcessing           *settings.ImageProcessingSettings `json:"image_processing"`
		SVGUploadPolicy           *string                           `json:"svg_upload_policy"`
		AccessLogEnabled          *bool                             `json:"access_log_enabled"`
		DefaultLocale             *string                           `json:"default_locale"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	next := current
	if req.PublicBaseURL != nil {
		next.PublicBaseURL = strings.TrimSpace(*req.PublicBaseURL)
	}
	if req.GlobalAccessMode != nil {
		next.GlobalAccessMode = strings.TrimSpace(*req.GlobalAccessMode)
	}
	if req.RegistrationEnabled != nil {
		next.RegistrationEnabled = *req.RegistrationEnabled
	}
	if req.AnonymousRateLimit != nil {
		next.AnonymousRateLimit = *req.AnonymousRateLimit
	}
	if req.AnonymousRateWindow != nil {
		next.AnonymousRateWindow = *req.AnonymousRateWindow
	}
	if req.RateLimitExceededBehavior != nil {
		next.RateLimitExceededBehavior = strings.TrimSpace(*req.RateLimitExceededBehavior)
	}
	if req.NoRefererBehavior != nil {
		next.NoRefererBehavior = strings.TrimSpace(*req.NoRefererBehavior)
	}
	if req.BlockResponseMode != nil {
		next.BlockResponseMode = strings.TrimSpace(*req.BlockResponseMode)
	}
	if req.BlockRedirectURL != nil {
		next.BlockRedirectURL = strings.TrimSpace(*req.BlockRedirectURL)
	}
	if req.ImageProcessing != nil {
		next.ImageProcessing = *req.ImageProcessing
	}
	if req.SVGUploadPolicy != nil {
		next.SVGUploadPolicy = strings.TrimSpace(*req.SVGUploadPolicy)
	}
	if req.AccessLogEnabled != nil {
		next.AccessLogEnabled = *req.AccessLogEnabled
	}
	if req.DefaultLocale != nil {
		next.DefaultLocale = strings.TrimSpace(*req.DefaultLocale)
	}
	next = settings.NormalizeAccessSettings(next)
	if err := a.settings.SetMany(r.Context(), map[string]any{
		"public_base_url":              next.PublicBaseURL,
		"global_access_mode":           next.GlobalAccessMode,
		"registration_enabled":         next.RegistrationEnabled,
		"anonymous_rate_limit":         next.AnonymousRateLimit,
		"anonymous_rate_window":        next.AnonymousRateWindow,
		"rate_limit_exceeded_behavior": next.RateLimitExceededBehavior,
		"no_referer_behavior":          next.NoRefererBehavior,
		"allow_no_referer":             next.NoRefererBehavior != "deny",
		"block_response_mode":          next.BlockResponseMode,
		"block_redirect_url":           next.BlockRedirectURL,
		"image_processing":             next.ImageProcessing,
		"svg_upload_policy":            next.SVGUploadPolicy,
		"svg_upload_enabled":           false,
		"access_log_enabled":           next.AccessLogEnabled,
		"access_logging_enabled":       next.AccessLogEnabled,
		"default_locale":               next.DefaultLocale,
	}, &actor.ID); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.authSvc.SetPublicBaseURL(next.PublicBaseURL)
	a.images.SetPublicBaseURL(next.PublicBaseURL)
	a.audit(r, &actor.ID, "settings.update", "settings", "access", settingsAuditMetadata(current, next))
	a.writeJSON(w, r, http.StatusOK, next)
}

func (a *API) adminListAllowedDomains(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.DomainsManage); !ok {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT id, pattern, enabled, created_by_user_id, created_at, updated_at
		FROM allowed_domains
		ORDER BY created_at DESC`)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	defer rows.Close()
	items := []accesscontrol.AllowedDomain{}
	for rows.Next() {
		var item accesscontrol.AllowedDomain
		var enabled int
		if err := rows.Scan(&item.ID, &item.Pattern, &enabled, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt); err != nil {
			a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
			return
		}
		item.Enabled = enabled == 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"domains": items})
}

func (a *API) adminCreateAllowedDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.DomainsManage)
	if !ok {
		return
	}
	var req struct {
		Pattern string `json:"pattern"`
		Enabled *bool  `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	pattern, err := accesscontrol.NormalizePattern(req.Pattern)
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_domain", "Invalid domain pattern.")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = a.db.ExecContext(r.Context(), `INSERT INTO allowed_domains(id, pattern, enabled, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, pattern, boolInt(enabled), actor.ID, now, now)
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_domain", "Allowed domain could not be created.")
		return
	}
	a.audit(r, &actor.ID, "allowed_domain.create", "allowed_domain", id, `{"pattern":`+quoteJSON(pattern)+`,"enabled":`+boolJSON(enabled)+`}`)
	a.writeJSON(w, r, http.StatusCreated, map[string]any{"id": id, "pattern": pattern, "enabled": enabled})
}

func (a *API) adminUpdateAllowedDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.DomainsManage)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Pattern *string `json:"pattern"`
		Enabled *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	sets := []string{"updated_at = ?"}
	args := []any{time.Now().UTC().Format(time.RFC3339Nano)}
	pattern := ""
	if req.Pattern != nil {
		normalized, err := accesscontrol.NormalizePattern(*req.Pattern)
		if err != nil {
			a.writeError(w, r, http.StatusBadRequest, "invalid_domain", "Invalid domain pattern.")
			return
		}
		pattern = normalized
		sets = append(sets, "pattern = ?")
		args = append(args, normalized)
	}
	if req.Enabled != nil {
		sets = append(sets, "enabled = ?")
		args = append(args, boolInt(*req.Enabled))
	}
	args = append(args, id)
	result, err := a.db.ExecContext(r.Context(), `UPDATE allowed_domains SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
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
		a.writeError(w, r, http.StatusNotFound, "not_found", "Allowed domain not found.")
		return
	}
	metadata := "{}"
	if pattern != "" {
		metadata = `{"pattern":` + quoteJSON(pattern) + `}`
	} else if req.Enabled != nil {
		metadata = `{"enabled":` + boolJSON(*req.Enabled) + `}`
	}
	a.audit(r, &actor.ID, "allowed_domain.update", "allowed_domain", id, metadata)
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminDeleteAllowedDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.DomainsManage)
	if !ok {
		return
	}
	id := r.PathValue("id")
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM allowed_domains WHERE id = ?`, id)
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
		a.writeError(w, r, http.StatusNotFound, "not_found", "Allowed domain not found.")
		return
	}
	a.audit(r, &actor.ID, "allowed_domain.delete", "allowed_domain", id, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func settingsAuditMetadata(before, after settings.AccessSettings) string {
	encoded, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return "{}"
	}
	return string(encoded)
}
