package main

import (
	"net/http"
	"net/url"
	"strings"
)

// contentSecurityPolicy builds the CSP of every response. Scripts, fonts and
// frames come only from this origin; styles also allow inline declarations
// (Vuetify injects its theme and index.html declares the cascade layers). In jwt
// mode the SPA also calls the auth server (token mint, logout), so its origin is
// allowed in connect-src. The document preview (GLD-087) shows the bytes it
// fetched from blob: object URLs: images (img-src) and PDFs in a frame
// (frame-src blob:, typed application/pdf by the SPA). The object maps load
// the tiles of the configured map source only (mapTileOrigins, GLD-080).
func contentSecurityPolicy(config serverConfig) string {
	tiles := mapTileOrigins(config.MapSource)
	connect := "'self'"
	if tiles.capabilities != "" {
		connect += " " + tiles.capabilities
	}
	if origin := authOrigin(config); origin != "" {
		connect += " " + origin
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: " + tiles.images,
		"font-src 'self' data:",
		"frame-src 'self' blob:",
		"connect-src " + connect,
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// Origins of the map tiles (SPA utils/lausanneMap.ts and utils/swisstopoMap.ts).
const (
	// lausanneTilesOrigin serves the City of Lausanne's tiles and the WMTS
	// capabilities the SPA reads them from (GLD-069).
	lausanneTilesOrigin = "https://tilesmn95.lausanne.ch"
	// swisstopoTilesOrigin serves swisstopo's tiles; the SPA builds their URLs
	// from the fixed LV95 grid, without fetching the capabilities.
	swisstopoTilesOrigin = "https://wmts.geo.admin.ch"
)

// tileOrigins are the origins a map source needs: images for the tiles, and
// the origin fetched for the capabilities ("" when none is fetched).
type tileOrigins struct {
	images, capabilities string
}

// mapTileOrigins returns the origins of a map source (GOELAND_MAP_SOURCE).
func mapTileOrigins(source string) tileOrigins {
	if source == mapSourceSwisstopo {
		return tileOrigins{images: swisstopoTilesOrigin}
	}
	return tileOrigins{images: lausanneTilesOrigin, capabilities: lausanneTilesOrigin}
}

// authOrigin returns the scheme://host of the auth server in jwt mode, or ""
// when the SPA never calls it (dev mode) or the URL is not absolute.
func authOrigin(config serverConfig) string {
	if config.AuthMode != "jwt" {
		return ""
	}
	parsed, err := url.Parse(config.AuthServerURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

// securityHeadersMiddleware sets the browser security headers on every response:
// the CSP, no MIME sniffing (uploaded blobs are served back), no framing, a
// referrer limited to the origin across sites, an isolated browsing context and
// no powerful features. HSTS is left to the TLS terminator (ingress), which alone
// knows whether the connection is HTTPS.
func securityHeadersMiddleware(csp string, next http.Handler) http.Handler {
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
