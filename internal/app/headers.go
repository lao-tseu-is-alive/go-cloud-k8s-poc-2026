package app

import (
	"net/url"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
)

// contentSecurityPolicy builds the CSP of every response (httpserver.
// ContentSecurityPolicy) with the origins this configuration needs: in jwt
// mode the SPA also calls the auth server (token mint, logout), so its origin
// is allowed in connect-src; the object maps load the tiles of the configured
// map source only (mapTileOrigins, GLD-080).
func contentSecurityPolicy(config serverConfig) string {
	tiles := mapTileOrigins(config.Frontend.MapSource)
	var connect []string
	if tiles.capabilities != "" {
		connect = append(connect, tiles.capabilities)
	}
	if origin := authOrigin(config.Auth); origin != "" {
		connect = append(connect, origin)
	}
	return httpserver.ContentSecurityPolicy([]string{tiles.images}, connect)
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
// when the SPA never calls it (dev and demo modes) or the URL is not absolute.
func authOrigin(auth authSettings) string {
	if auth.Mode != "jwt" {
		return ""
	}
	parsed, err := url.Parse(auth.ServerURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
