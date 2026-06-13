package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const SessionCookieName = "image_host_session"
const CSRFCookieName = "image_host_csrf"
const CSRFHeaderName = "X-CSRF-Token"
const APITokenPrefix = "ihp_"
const MaxSignedURLDuration = 7 * 24 * time.Hour

type User struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	Email       *string `json:"email,omitempty"`
	Role        string  `json:"role"`
	Status      string  `json:"status"`
	Locale      *string `json:"locale,omitempty"`
}

type Service struct {
	db            *sql.DB
	publicBaseURL string
	signingSecret string
}

func NewService(db *sql.DB, publicBaseURL, signingSecret string) *Service {
	return &Service{db: db, publicBaseURL: publicBaseURL, signingSecret: signingSecret}
}

func (s *Service) CreateSession(userID, userAgent, ipAddress string) (string, time.Time, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	expires := now.Add(7 * 24 * time.Hour)
	_, err = s.db.Exec(`INSERT INTO sessions(id, user_id, session_hash, created_at, expires_at, user_agent, ip_address)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), userID, s.HashToken(token), now.Format(time.RFC3339Nano), expires.Format(time.RFC3339Nano), userAgent, ipAddress)
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

func (s *Service) UserForToken(token string) (*User, error) {
	if token == "" {
		return nil, sql.ErrNoRows
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	row := s.db.QueryRow(`SELECT u.id, u.username, u.display_name, u.email, u.role, u.status, u.locale
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.session_hash = ? AND s.expires_at > ? AND u.status = 'active' AND u.role != 'disabled'`,
		s.HashToken(token), now)
	var user User
	if err := row.Scan(&user.ID, &user.Username, &user.DisplayName, &user.Email, &user.Role, &user.Status, &user.Locale); err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`UPDATE sessions SET last_seen_at = ? WHERE session_hash = ?`, now, s.HashToken(token))
	return &user, nil
}

func (s *Service) UserForBearerToken(token string) (*User, error) {
	if token == "" {
		return nil, sql.ErrNoRows
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tokenHash := s.HashToken(token)
	row := s.db.QueryRow(`SELECT u.id, u.username, u.display_name, u.email, u.role, u.status, u.locale
		FROM api_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ? AND t.revoked_at IS NULL AND u.status = 'active' AND u.role != 'disabled'`,
		tokenHash)
	var user User
	if err := row.Scan(&user.ID, &user.Username, &user.DisplayName, &user.Email, &user.Role, &user.Status, &user.Locale); err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`UPDATE api_tokens SET last_used_at = ? WHERE token_hash = ?`, now, tokenHash)
	return &user, nil
}

func (s *Service) DeleteSession(token string) error {
	if token == "" {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM sessions WHERE session_hash = ?`, s.HashToken(token))
	return err
}

func (s *Service) HashToken(token string) string {
	sum := sha256.Sum256([]byte(s.signingSecret + ":" + token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Service) SignedImageURL(imageID string, expires time.Time) (string, error) {
	return s.SignedImageURLForBase(s.publicBaseURL, imageID, expires)
}

func (s *Service) SignedImageURLForBase(publicBaseURL, imageID string, expires time.Time) (string, error) {
	if imageID == "" {
		return "", fmt.Errorf("image id is required")
	}
	expires = expires.UTC()
	if expires.Before(time.Now().UTC()) {
		return "", fmt.Errorf("expires must be in the future")
	}
	if time.Until(expires) > MaxSignedURLDuration {
		return "", fmt.Errorf("expires exceeds maximum duration")
	}
	path := "/i/" + imageID
	expiresUnix := strconv.FormatInt(expires.Unix(), 10)
	sig := s.signImagePath(path, expiresUnix)
	parsed, err := url.Parse(strings.TrimRight(publicBaseURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		parsed = &url.URL{Path: path}
	} else {
		parsed.Path = strings.TrimRight(parsed.Path, "/") + path
	}
	query := parsed.Query()
	query.Set("expires", expiresUnix)
	query.Set("sig", sig)
	parsed.RawQuery = query.Encode()
	parsed.Fragment = ""
	return parsed.String(), nil
}

func (s *Service) SetPublicBaseURL(publicBaseURL string) {
	if strings.TrimSpace(publicBaseURL) != "" {
		s.publicBaseURL = strings.TrimSpace(publicBaseURL)
	}
}

func (s *Service) VerifySignedImageURL(imageID, expiresRaw, sig string, now time.Time) bool {
	if imageID == "" || expiresRaw == "" || sig == "" {
		return false
	}
	expiresUnix, err := strconv.ParseInt(expiresRaw, 10, 64)
	if err != nil {
		return false
	}
	if !now.UTC().Before(time.Unix(expiresUnix, 0).UTC()) {
		return false
	}
	expected := s.signImagePath("/i/"+imageID, expiresRaw)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func (s *Service) signImagePath(path, expiresRaw string) string {
	mac := hmac.New(sha256.New, []byte(s.signingSecret))
	_, _ = mac.Write([]byte("GET\n" + path + "\nexpires=" + expiresRaw))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) Cookie(token string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(s.publicBaseURL),
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	}
}

func (s *Service) NewCSRFCookie(expires time.Time) (*http.Cookie, string, error) {
	token, err := randomToken(32)
	if err != nil {
		return nil, "", err
	}
	return &http.Cookie{
		Name:     CSRFCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(s.publicBaseURL),
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	}, token, nil
}

func (s *Service) ExpiredCookie() *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(s.publicBaseURL),
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
	}
}

func (s *Service) ExpiredCSRFCookie() *http.Cookie {
	return &http.Cookie{
		Name:     CSRFCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(s.publicBaseURL),
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
	}
}

func randomToken(bytes int) (string, error) {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func NewAPIToken() (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	return APITokenPrefix + token, nil
}

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "https"
}

func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func PublicUser(user *User) map[string]any {
	if user == nil {
		return map[string]any{"authenticated": false, "user": nil}
	}
	return map[string]any{
		"authenticated": true,
		"user":          user,
	}
}

func AuditMetadata(username string, ok bool) string {
	return fmt.Sprintf(`{"username":%q,"success":%t}`, username, ok)
}
