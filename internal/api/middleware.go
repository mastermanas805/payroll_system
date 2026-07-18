package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
)

// claims is the expected JWT payload shape: sub -> Actor.ID, role -> Actor.Role.
type claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

// Authenticate parses the "Authorization: Bearer <jwt>" header, validates its
// signature/expiry against secret, and populates authctx.Actor from claims.
// 401s on any failure. Stateless — no session store.
func Authenticate(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if !strings.HasPrefix(header, prefix) {
				httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing bearer token"})
				return
			}
			tokenString := strings.TrimPrefix(header, prefix)

			var c claims
			token, err := jwt.ParseWithClaims(tokenString, &c, func(t *jwt.Token) (any, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrTokenSignatureInvalid
				}
				return secret, nil
			})
			if err != nil || !token.Valid {
				httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired token"})
				return
			}

			actor := authctx.Actor{ID: c.Subject, Role: authctx.Role(c.Role)}
			ctx := authctx.WithActor(r.Context(), actor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole 403s unless the actor's role is one of roles.
func RequireRole(roles ...authctx.Role) func(http.Handler) http.Handler {
	allowed := make(map[authctx.Role]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := authctx.ActorFromContext(r.Context())
			if !ok || !allowed[actor.Role] {
				httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireSelfOrRole allows the request through if the actor's role is role,
// or if actor.ID equals the "id" path parameter (e.g. GET /employees/{id}/payslips).
func RequireSelfOrRole(role authctx.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := authctx.ActorFromContext(r.Context())
			if !ok {
				httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
				return
			}
			if actor.Role == role || actor.ID == r.PathValue("id") {
				next.ServeHTTP(w, r)
				return
			}
			httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		})
	}
}

// Recover catches panics in downstream handlers, logs them, and responds 500
// instead of crashing the process.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic recovered", "panic", rec, "path", r.URL.Path)
					httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// RequestLogging logs method, path, status, and duration for every request.
func RequestLogging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "duration", time.Since(start).String())
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(status int) {
	sw.status = status
	sw.ResponseWriter.WriteHeader(status)
}
