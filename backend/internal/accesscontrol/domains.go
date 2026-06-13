package accesscontrol

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"strings"
)

type AllowedDomain struct {
	ID              string  `json:"id"`
	Pattern         string  `json:"pattern"`
	Enabled         bool    `json:"enabled"`
	CreatedByUserID *string `json:"created_by_user_id,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

var ErrInvalidPattern = errors.New("invalid domain pattern")

func NormalizePattern(raw string) (string, error) {
	pattern := strings.ToLower(strings.TrimSpace(raw))
	if pattern == "" {
		return "", ErrInvalidPattern
	}
	if strings.Contains(pattern, "://") {
		parsed, err := url.Parse(pattern)
		if err != nil || parsed.Host == "" {
			return "", ErrInvalidPattern
		}
		pattern = parsed.Host
	} else if slash := strings.IndexByte(pattern, '/'); slash >= 0 {
		pattern = pattern[:slash]
	}
	pattern = strings.TrimSuffix(strings.TrimSpace(pattern), ".")
	if pattern == "" {
		return "", ErrInvalidPattern
	}
	if strings.HasPrefix(pattern, "*.") {
		host, err := normalizeHost(pattern[2:])
		if err != nil || host == "" || strings.Contains(host, "*") {
			return "", ErrInvalidPattern
		}
		return "*." + host, nil
	}
	if strings.Contains(pattern, "*") {
		return "", ErrInvalidPattern
	}
	return normalizeHost(pattern)
}

func HostFromReferer(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	host, err := normalizeHost(parsed.Host)
	if err != nil {
		return "", false
	}
	return host, true
}

func MatchesPattern(host, pattern string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	pattern = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(pattern), "."))
	if strings.HasPrefix(pattern, "*.") {
		suffix := strings.TrimPrefix(pattern, "*.")
		return strings.HasSuffix(host, "."+suffix)
	}
	return host == pattern
}

func RefererAllowed(ctx context.Context, db *sql.DB, referer, noRefererBehavior string) (bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, pattern, enabled, created_by_user_id, created_at, updated_at
		FROM allowed_domains
		WHERE enabled = 1
		ORDER BY created_at DESC`)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	patterns := []string{}
	for rows.Next() {
		var item AllowedDomain
		var enabled int
		if err := rows.Scan(&item.ID, &item.Pattern, &enabled, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return false, err
		}
		patterns = append(patterns, item.Pattern)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}

	if strings.TrimSpace(referer) == "" {
		return noRefererBehavior != "deny", nil
	}
	if len(patterns) == 0 {
		return true, nil
	}
	host, ok := HostFromReferer(referer)
	if !ok {
		return false, nil
	}
	for _, pattern := range patterns {
		if MatchesPattern(host, pattern) {
			return true, nil
		}
	}
	return false, nil
}

func normalizeHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	if host == "" {
		return "", ErrInvalidPattern
	}
	if splitHost, _, err := net.SplitHostPort(host); err == nil {
		host = splitHost
	} else if strings.Count(host, ":") == 1 {
		if before, _, ok := strings.Cut(host, ":"); ok {
			host = before
		}
	}
	host = strings.Trim(strings.TrimSuffix(host, "."), "[]")
	if host == "" || strings.ContainsAny(host, " \t\r\n") {
		return "", ErrInvalidPattern
	}
	return host, nil
}
