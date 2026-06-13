package middleware

import (
	"context"
	"net/http"

	"image-host/backend/internal/auth"
)

type contextKey string

const (
	requestIDKey  contextKey = "request_id"
	userKey       contextKey = "user"
	authSourceKey contextKey = "auth_source"
)

func RequestIDFromContext(ctx context.Context) string {
	if value, ok := ctx.Value(requestIDKey).(string); ok {
		return value
	}
	return ""
}

func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

func UserFromRequest(r *http.Request) *auth.User {
	if user, ok := r.Context().Value(userKey).(*auth.User); ok {
		return user
	}
	return nil
}

func WithUser(ctx context.Context, user *auth.User) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func AuthSourceFromRequest(r *http.Request) string {
	if source, ok := r.Context().Value(authSourceKey).(string); ok {
		return source
	}
	return ""
}

func WithAuthSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, authSourceKey, source)
}
