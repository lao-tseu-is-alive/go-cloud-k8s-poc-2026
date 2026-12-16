package httpserver

import (
	"net/http"
	"strings"
)

// ContentSecurityPolicy builds a CSP. Scripts, fonts and frames come only from
// this origin; styles also allow inline declarations (Vuetify injects its
// theme and index.html declares the cascade layers). The document preview
// (GLD-087) shows the bytes it fetched from blob: object URLs: images
// (img-src) and PDFs in a frame (frame-src blob:, typed application/pdf by the
// SPA). images are the other origins images load from (map tiles), connect
// the other origins the SPA fetches from (an auth server, map capabilities).
func ContentSecurityPolicy(images, connect []string) string {
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		strings.Join(append([]string{"img-src 'self' data: blob:"}, images...), " "),
		"font-src 'self' data:",
		"frame-src 'self' blob:",
		strings.Join(append([]string{"connect-src 'self'"}, connect...), " "),
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// SecurityHeaders sets the browser security headers on every response:
// the CSP, no MIME sniffing (uploaded blobs are served back), no framing, a
// referrer limited to the origin across sites, an isolated browsing context and
// no powerful features. HSTS is left to the TLS terminator (ingress), which alone
// knows whether the connection is HTTPS.
func SecurityHeaders(csp string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		header := writer.Header()
		header.Set("Content-Security-Policy", csp)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		next.ServeHTTP(writer, request)
	})
}
