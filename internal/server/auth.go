package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// BearerToken extracts the secret from an "Authorization: Bearer <secret>"
// header. The scheme is matched case-insensitively.
func BearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, secret, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	secret = strings.TrimSpace(secret)
	return secret, secret != ""
}

// AuthenticateBearer resolves the request's bearer token to a core.Actor.
// Missing, malformed, unknown or revoked tokens yield a core Unauthorized
// error, which adapters render as HTTP 401.
func AuthenticateBearer(ctx context.Context, svc *core.Service, r *http.Request) (core.Actor, error) {
	secret, ok := BearerToken(r)
	if !ok {
		return core.Actor{}, core.NewError(core.Unauthorized, "missing API token: send the header \"Authorization: Bearer memi_...\"")
	}
	return svc.AuthenticateToken(ctx, secret)
}

type actorKey struct{}

// WithActor returns a context carrying the authenticated actor.
func WithActor(ctx context.Context, a core.Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFromContext returns the actor stored by RequireBearer or WithActor.
func ActorFromContext(ctx context.Context) (core.Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(core.Actor)
	return a, ok
}

// RequireBearer wraps next so it only runs for requests with a valid API
// token; the actor is available through ActorFromContext. Failures are
// answered with 401 and a WWW-Authenticate header. Adapters that need their
// own error format (REST JSON) may call AuthenticateBearer directly instead.
func RequireBearer(svc *core.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := AuthenticateBearer(r.Context(), svc, r)
		if err != nil {
			status := core.HTTPStatus(err)
			if status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="memi"`)
			}
			http.Error(w, err.Error(), status)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), a)))
	})
}
