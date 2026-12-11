package auth

import (
	"context"
	"net/http"

	"payup/internal/store"
)

const SessionCookie = "payup_session"

type contextKey struct{}

func CurrentAccount(ctx context.Context) (store.Account, bool) {
	account, ok := ctx.Value(contextKey{}).(store.Account)
	return account, ok
}

func RequireSession(s *store.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookie)
			if err != nil {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}
			account, err := s.AccountForSession(r.Context(), HashToken(cookie.Value))
			if err != nil {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), contextKey{}, account)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
