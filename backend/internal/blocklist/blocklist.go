package blocklist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

const (
	TypeDomain       = "domain"
	TypeDomainSuffix = "domain_suffix"
	TypeIP           = "ip"
	TypeCIDR         = "cidr"
	TypeUserAgent    = "user_agent"
)

var ErrInvalidRule = errors.New("invalid block rule")

type Rule struct {
	ID              string  `json:"id" yaml:"id"`
	Type            string  `json:"type" yaml:"type"`
	Value           string  `json:"value" yaml:"value"`
	Organization    *string `json:"organization,omitempty" yaml:"organization"`
	Description     *string `json:"description,omitempty" yaml:"description"`
	Source          string  `json:"source" yaml:"source"`
	Enabled         bool    `json:"enabled" yaml:"enabled"`
	CreatedByUserID *string `json:"created_by_user_id,omitempty" yaml:"created_by_user_id"`
	CreatedAt       string  `json:"created_at" yaml:"created_at"`
	UpdatedAt       string  `json:"updated_at" yaml:"updated_at"`
}

type Filters struct {
	Type         string
	Organization string
	Enabled      *bool
	Source       string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context, filters Filters) ([]Rule, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if filters.Type != "" {
		where = append(where, "type = ?")
		args = append(args, filters.Type)
	}
	if filters.Organization != "" {
		where = append(where, "organization = ?")
		args = append(args, filters.Organization)
	}
	if filters.Enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, boolInt(*filters.Enabled))
	}
	if filters.Source != "" {
		where = append(where, "source = ?")
		args = append(args, filters.Source)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, type, value, organization, description, source, enabled, created_by_user_id, created_at, updated_at
		FROM block_rules
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []Rule
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (r *Repository) Enabled(ctx context.Context) ([]Rule, error) {
	return r.List(ctx, Filters{Enabled: ptrBool(true)})
}

func (r *Repository) Get(ctx context.Context, id string) (Rule, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, type, value, organization, description, source, enabled, created_by_user_id, created_at, updated_at
		FROM block_rules WHERE id = ?`, id)
	return scanRule(row)
}

func (r *Repository) Create(ctx context.Context, input Rule) (Rule, error) {
	normalized, err := Normalize(input)
	if err != nil {
		return Rule{}, err
	}
	if normalized.Source == "" {
		normalized.Source = "admin"
	}
	if normalized.ID == "" {
		normalized.ID = uuid.NewString()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	normalized.CreatedAt = now
	normalized.UpdatedAt = now
	_, err = r.db.ExecContext(ctx, `INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		normalized.ID, normalized.Type, normalized.Value, normalized.Organization, normalized.Description, normalized.Source, boolInt(normalized.Enabled), normalized.CreatedByUserID, normalized.CreatedAt, normalized.UpdatedAt)
	if err != nil {
		return Rule{}, err
	}
	return normalized, nil
}

func (r *Repository) Update(ctx context.Context, id string, patch RulePatch) error {
	current, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	next := current
	if patch.Type != nil {
		next.Type = strings.TrimSpace(*patch.Type)
	}
	if patch.Value != nil {
		next.Value = strings.TrimSpace(*patch.Value)
	}
	if patch.OrganizationSet {
		next.Organization = cleanPtr(patch.Organization)
	}
	if patch.DescriptionSet {
		next.Description = cleanPtr(patch.Description)
	}
	if patch.Source != nil {
		next.Source = strings.TrimSpace(*patch.Source)
	}
	if patch.Enabled != nil {
		next.Enabled = *patch.Enabled
	}
	normalized, err := Normalize(next)
	if err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, `UPDATE block_rules
		SET type = ?, value = ?, organization = ?, description = ?, source = ?, enabled = ?, updated_at = ?
		WHERE id = ?`,
		normalized.Type, normalized.Value, normalized.Organization, normalized.Description, normalized.Source, boolInt(normalized.Enabled),
		time.Now().UTC().Format(time.RFC3339Nano), id)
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
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM block_rules WHERE id = ?`, id)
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
	return nil
}

type RulePatch struct {
	Type            *string
	Value           *string
	Organization    *string
	OrganizationSet bool
	Description     *string
	DescriptionSet  bool
	Source          *string
	Enabled         *bool
}

type Scanner interface {
	Scan(dest ...any) error
}

func scanRule(scanner Scanner) (Rule, error) {
	var rule Rule
	var enabled int
	if err := scanner.Scan(&rule.ID, &rule.Type, &rule.Value, &rule.Organization, &rule.Description, &rule.Source, &enabled, &rule.CreatedByUserID, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
		return Rule{}, err
	}
	rule.Enabled = enabled == 1
	return rule, nil
}

func Normalize(input Rule) (Rule, error) {
	input.Type = strings.TrimSpace(input.Type)
	input.Value = strings.TrimSpace(input.Value)
	input.Source = strings.TrimSpace(input.Source)
	switch input.Source {
	case "", "seed", "config", "admin":
	default:
		return Rule{}, fmt.Errorf("%w: source", ErrInvalidRule)
	}
	switch input.Type {
	case TypeDomain:
		host, err := normalizeHost(input.Value)
		if err != nil {
			return Rule{}, err
		}
		input.Value = host
	case TypeDomainSuffix:
		host, err := normalizeHost(strings.TrimPrefix(input.Value, "."))
		if err != nil {
			return Rule{}, err
		}
		input.Value = host
	case TypeIP:
		addr, err := netip.ParseAddr(input.Value)
		if err != nil {
			return Rule{}, fmt.Errorf("%w: ip", ErrInvalidRule)
		}
		input.Value = addr.String()
	case TypeCIDR:
		prefix, err := netip.ParsePrefix(input.Value)
		if err != nil {
			return Rule{}, fmt.Errorf("%w: cidr", ErrInvalidRule)
		}
		input.Value = prefix.Masked().String()
	case TypeUserAgent:
		if input.Value == "" {
			return Rule{}, fmt.Errorf("%w: user_agent", ErrInvalidRule)
		}
	default:
		return Rule{}, fmt.Errorf("%w: type", ErrInvalidRule)
	}
	input.Organization = cleanPtr(input.Organization)
	input.Description = cleanPtr(input.Description)
	return input, nil
}

type Request struct {
	SourceIP  string
	Host      string
	Referer   string
	UserAgent string
	Path      string
	Method    string
}

type Match struct {
	Rule Rule
}

type Matcher struct {
	repo  *Repository
	mu    sync.RWMutex
	rules []compiledRule
}

func NewMatcher(db *sql.DB) *Matcher {
	return &Matcher{repo: NewRepository(db)}
}

func (m *Matcher) Refresh(ctx context.Context) error {
	rules, err := m.repo.Enabled(ctx)
	if err != nil {
		return err
	}
	compiled := make([]compiledRule, 0, len(rules))
	for _, rule := range rules {
		item, err := compile(rule)
		if err != nil {
			continue
		}
		compiled = append(compiled, item)
	}
	m.mu.Lock()
	m.rules = compiled
	m.mu.Unlock()
	return nil
}

func (m *Matcher) Match(req Request) (Match, bool) {
	sourceIP, _ := netip.ParseAddr(strings.TrimSpace(req.SourceIP))
	hosts := hostsForRequest(req)
	ua := strings.ToLower(req.UserAgent)
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, rule := range m.rules {
		if rule.matches(sourceIP, hosts, ua) {
			return Match{Rule: rule.Rule}, true
		}
	}
	return Match{}, false
}

type compiledRule struct {
	Rule      Rule
	ip        netip.Addr
	prefix    netip.Prefix
	uaNeedle  string
	hostValue string
}

func compile(rule Rule) (compiledRule, error) {
	normalized, err := Normalize(rule)
	if err != nil {
		return compiledRule{}, err
	}
	item := compiledRule{Rule: normalized, hostValue: strings.ToLower(normalized.Value), uaNeedle: strings.ToLower(normalized.Value)}
	switch normalized.Type {
	case TypeIP:
		item.ip, err = netip.ParseAddr(normalized.Value)
	case TypeCIDR:
		item.prefix, err = netip.ParsePrefix(normalized.Value)
	}
	return item, err
}

func (r compiledRule) matches(sourceIP netip.Addr, hosts []string, ua string) bool {
	switch r.Rule.Type {
	case TypeIP:
		return sourceIP.IsValid() && sourceIP == r.ip
	case TypeCIDR:
		return sourceIP.IsValid() && r.prefix.Contains(sourceIP)
	case TypeDomain:
		for _, host := range hosts {
			if host == r.hostValue {
				return true
			}
		}
	case TypeDomainSuffix:
		for _, host := range hosts {
			if host == r.hostValue || strings.HasSuffix(host, "."+r.hostValue) {
				return true
			}
		}
	case TypeUserAgent:
		return strings.Contains(ua, r.uaNeedle)
	}
	return false
}

func hostsForRequest(req Request) []string {
	candidates := []string{req.Host}
	if refererHost, ok := hostFromURL(req.Referer); ok {
		candidates = append(candidates, refererHost)
	}
	seen := map[string]bool{}
	hosts := []string{}
	for _, raw := range candidates {
		host, err := normalizeHost(raw)
		if err == nil && !seen[host] {
			seen[host] = true
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func hostFromURL(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	return parsed.Host, true
}

func normalizeHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	if host == "" {
		return "", fmt.Errorf("%w: host", ErrInvalidRule)
	}
	if strings.Contains(host, "://") {
		parsed, err := url.Parse(host)
		if err != nil || parsed.Host == "" {
			return "", fmt.Errorf("%w: host", ErrInvalidRule)
		}
		host = parsed.Host
	}
	if splitHost, _, err := net.SplitHostPort(host); err == nil {
		host = splitHost
	} else if strings.Count(host, ":") == 1 {
		if before, _, ok := strings.Cut(host, ":"); ok {
			host = before
		}
	}
	host = strings.Trim(strings.TrimSuffix(host, "."), "[]")
	if host == "" || strings.ContainsAny(host, " \t\r\n/") {
		return "", fmt.Errorf("%w: host", ErrInvalidRule)
	}
	return host, nil
}

func SeedFromSQL(ctx context.Context, db *sql.DB, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	_, err = db.ExecContext(ctx, string(bytes))
	return err
}

type yamlRules struct {
	Rules []yamlRule `yaml:"rules"`
}

type yamlRule struct {
	Type         string  `yaml:"type"`
	Value        string  `yaml:"value"`
	Organization *string `yaml:"organization"`
	Description  *string `yaml:"description"`
	Enabled      *bool   `yaml:"enabled"`
}

func ImportYAML(ctx context.Context, db *sql.DB, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var doc yamlRules
	if err := yaml.Unmarshal(bytes, &doc); err != nil {
		return err
	}
	repo := NewRepository(db)
	for _, item := range doc.Rules {
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		rule := Rule{
			Type:         item.Type,
			Value:        item.Value,
			Organization: item.Organization,
			Description:  item.Description,
			Source:       "config",
			Enabled:      enabled,
		}
		normalized, err := Normalize(rule)
		if err != nil {
			return err
		}
		var exists int
		err = db.QueryRowContext(ctx, `SELECT 1 FROM block_rules WHERE type = ? AND value = ?`, normalized.Type, normalized.Value).Scan(&exists)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err := repo.Create(ctx, normalized); err != nil {
			return err
		}
	}
	return nil
}

func cleanPtr(value *string) *string {
	if value == nil {
		return nil
	}
	cleaned := strings.TrimSpace(*value)
	if cleaned == "" {
		return nil
	}
	return &cleaned
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func ptrBool(value bool) *bool {
	return &value
}
