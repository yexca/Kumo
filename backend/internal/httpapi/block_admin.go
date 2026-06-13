package httpapi

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"image-host/backend/internal/blocklist"
	"image-host/backend/internal/middleware"
	"image-host/backend/internal/rbac"
)

func (a *API) adminListBlockRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.BlocklistsManage); !ok {
		return
	}
	var enabled *bool
	if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid enabled filter.")
			return
		}
		enabled = &parsed
	}
	rules, err := blocklist.NewRepository(a.db).List(r.Context(), blocklist.Filters{
		Type:         strings.TrimSpace(r.URL.Query().Get("type")),
		Organization: strings.TrimSpace(r.URL.Query().Get("organization")),
		Enabled:      enabled,
		Source:       strings.TrimSpace(r.URL.Query().Get("source")),
	})
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{"rules": rules})
}

func (a *API) adminCreateBlockRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.BlocklistsManage)
	if !ok {
		return
	}
	var req struct {
		Type         string  `json:"type"`
		Value        string  `json:"value"`
		Organization *string `json:"organization"`
		Description  *string `json:"description"`
		Enabled      *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule, err := blocklist.NewRepository(a.db).Create(r.Context(), blocklist.Rule{
		Type:            req.Type,
		Value:           req.Value,
		Organization:    req.Organization,
		Description:     req.Description,
		Source:          "admin",
		Enabled:         enabled,
		CreatedByUserID: &actor.ID,
	})
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_block_rule", "Invalid block rule.")
		return
	}
	a.refreshBlocker(r)
	a.audit(r, &actor.ID, "block_rule.create", "block_rule", rule.ID, blockRuleAudit(rule))
	a.writeJSON(w, r, http.StatusCreated, rule)
}

func (a *API) adminUpdateBlockRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.BlocklistsManage)
	if !ok {
		return
	}
	var req struct {
		Type         *string `json:"type"`
		Value        *string `json:"value"`
		Organization *string `json:"organization"`
		Description  *string `json:"description"`
		Source       *string `json:"source"`
		Enabled      *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_request", "Invalid request body.")
		return
	}
	patch := blocklist.RulePatch{
		Type:            req.Type,
		Value:           req.Value,
		Organization:    req.Organization,
		OrganizationSet: req.Organization != nil,
		Description:     req.Description,
		DescriptionSet:  req.Description != nil,
		Source:          req.Source,
		Enabled:         req.Enabled,
	}
	id := r.PathValue("id")
	err := blocklist.NewRepository(a.db).Update(r.Context(), id, patch)
	if errors.Is(err, sql.ErrNoRows) {
		a.writeError(w, r, http.StatusNotFound, "not_found", "Block rule not found.")
		return
	}
	if err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_block_rule", "Invalid block rule.")
		return
	}
	a.refreshBlocker(r)
	a.audit(r, &actor.ID, "block_rule.update", "block_rule", id, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminDeleteBlockRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requirePermission(w, r, rbac.BlocklistsManage)
	if !ok {
		return
	}
	id := r.PathValue("id")
	err := blocklist.NewRepository(a.db).Delete(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		a.writeError(w, r, http.StatusNotFound, "not_found", "Block rule not found.")
		return
	}
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.refreshBlocker(r)
	a.audit(r, &actor.ID, "block_rule.delete", "block_rule", id, "{}")
	a.writeJSON(w, r, http.StatusOK, map[string]any{})
}

func (a *API) adminLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requirePermission(w, r, rbac.LogsView); !ok {
		return
	}
	logType := strings.TrimSpace(r.URL.Query().Get("type"))
	if logType == "" {
		logType = "blocked"
	}
	if !validLogType(logType) {
		a.writeError(w, r, http.StatusBadRequest, "invalid_log_type", "Invalid log type.")
		return
	}
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		a.writeError(w, r, http.StatusBadRequest, "invalid_date", "Invalid log date.")
		return
	}
	offset := parseLimit(r.URL.Query().Get("offset"), 0, 1_000_000)
	limit := parseLimit(r.URL.Query().Get("limit"), 100, 500)
	entries, nextOffset, exists, err := readLogPage(filepath.Join(a.cfg.LogPath, logType+"-"+date+".log"), offset, limit)
	if err != nil {
		a.writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	a.writeJSON(w, r, http.StatusOK, map[string]any{
		"type":        logType,
		"date":        date,
		"offset":      offset,
		"limit":       limit,
		"next_offset": nextOffset,
		"exists":      exists,
		"entries":     entries,
	})
}

func (a *API) refreshBlocker(r *http.Request) {
	if err := a.blocker.Refresh(r.Context()); err != nil {
		a.logger.App().Printf("blocklist refresh failed request_id=%s err=%v", middleware.RequestIDFromContext(r.Context()), err)
	}
}

func blockRuleAudit(rule blocklist.Rule) string {
	encoded, err := json.Marshal(map[string]any{"type": rule.Type, "value": rule.Value, "source": rule.Source, "enabled": rule.Enabled})
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func validLogType(value string) bool {
	switch value {
	case "app", "auth", "upload", "blocked", "audit", "access":
		return true
	default:
		return false
	}
}

func readLogPage(path string, offset, limit int) ([]map[string]any, int, bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []map[string]any{}, offset, false, nil
	}
	if err != nil {
		return nil, offset, false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	entries := []map[string]any{}
	lineNo := 0
	for scanner.Scan() {
		if lineNo < offset {
			lineNo++
			continue
		}
		if len(entries) >= limit {
			break
		}
		raw := scanner.Text()
		entry := map[string]any{"line": lineNo + 1, "raw": raw}
		var parsed any
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			entry["json"] = parsed
		}
		entries = append(entries, entry)
		lineNo++
	}
	if err := scanner.Err(); err != nil {
		return nil, offset, true, err
	}
	return entries, offset + len(entries), true, nil
}
