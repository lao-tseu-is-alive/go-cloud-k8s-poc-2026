package httpserver

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
)

// BearerAuth guards a plain HTTP handler (one that is NOT served through
// the Connect/Vanguard transcoder, and therefore misses the Connect auth
// interceptor) with the same bearer-token verifier used everywhere else, and
// requires scope (e.g. the write scope for uploads, which register content). On
// success the authenticated user is stored in the request context.
func BearerAuth(verifier authadapter.TokenVerifier, log *slog.Logger, scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if verifier == nil {
			observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "token verifier is not configured"})
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			observability.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "valid bearer token is required"})
			return
		}
		user, err := verifier.VerifyBearerToken(r.Context(), parts[1])
		if err != nil || user == nil || user.AppUserID <= 0 {
			log.Warn("bearer token verification failed", "error", err, "path", r.URL.Path)
			observability.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid bearer token"})
			return
		}
		if !user.HasScope(scope) {
			observability.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "required scope is missing"})
			return
		}
		next.ServeHTTP(w, r.WithContext(authadapter.ContextWithUser(r.Context(), user)))
	})
}
