package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"codecamp-ide/api/internal/store"
)

type ctxKey struct{}

// WithUser attaches a user to the context. Exported for middleware and tests.
func WithUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom returns the authenticated user placed in the context by
// RequireAuth.
func UserFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(store.User)
	return u, ok
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

// RequireAuth rejects requests without a valid session token and stores the
// session's user in the request context.
func RequireAuth(s store.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" {
				writeErr(w, http.StatusUnauthorized, errors.New("not signed in"))
				return
			}
			u, err := s.GetSessionUser(token)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, errors.New("session expired"))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}

// RequireInstructor must run after RequireAuth; it rejects non-instructors.
func RequireInstructor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFrom(r.Context())
		if !ok || u.Role != store.RoleInstructor {
			writeErr(w, http.StatusForbidden, errors.New("instructors only"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
