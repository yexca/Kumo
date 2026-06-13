package middleware

import (
	"crypto/subtle"
	"database/sql"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/logging"
)

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = "req_" + uuid.NewString()
		}
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(WithRequestID(r.Context(), requestID)))
	})
}

func Recover(logger *logging.Logger, writeError func(http.ResponseWriter, *http.Request, int, string, string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.App().Printf("panic request_id=%s err=%v stack=%s", RequestIDFromContext(r.Context()), recovered, string(debug.Stack()))
					writeError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error.")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func Authenticate(authService *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(auth.SessionCookieName)
			if err == nil {
				user, err := authService.UserForToken(cookie.Value)
				if err == nil {
					r = r.WithContext(WithUser(r.Context(), user))
					r = r.WithContext(WithAuthSource(r.Context(), "cookie"))
					next.ServeHTTP(w, r)
					return
				} else if err != sql.ErrNoRows {
					fmt.Printf("session validation failed: %v\n", err)
				}
			}
			if token := bearerToken(r.Header.Get("Authorization")); token != "" {
				user, err := authService.UserForBearerToken(token)
				if err == nil {
					r = r.WithContext(WithUser(r.Context(), user))
					r = r.WithContext(WithAuthSource(r.Context(), "bearer"))
				} else if err != sql.ErrNoRows {
					fmt.Printf("bearer token validation failed: %v\n", err)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func CSRF(writeError func(http.ResponseWriter, *http.Request, int, string, string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !unsafeMethod(r.Method) || AuthSourceFromRequest(r) != "cookie" {
				next.ServeHTTP(w, r)
				return
			}
			cookie, err := r.Cookie(auth.CSRFCookieName)
			header := strings.TrimSpace(r.Header.Get(auth.CSRFHeaderName))
			if err != nil || cookie.Value == "" || header == "" ||
				subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(header)) != 1 {
				writeError(w, r, http.StatusForbidden, "forbidden", "CSRF token is missing or invalid.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func unsafeMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func bearerToken(header string) string {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func Chain(handler http.Handler, middleware ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	return handler
}
