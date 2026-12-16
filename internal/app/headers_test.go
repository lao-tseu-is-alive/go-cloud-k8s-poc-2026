package app

import (
	"strings"
	"testing"
)

func TestContentSecurityPolicyAllowsTheAuthServerOnlyInJWTMode(t *testing.T) {
	jwt := contentSecurityPolicy(serverConfig{Auth: authSettings{Mode: "jwt", ServerURL: "http://localhost:9090/some/path"}})
	if !strings.Contains(jwt, "connect-src 'self' https://tilesmn95.lausanne.ch http://localhost:9090;") {
		t.Fatalf("jwt mode must allow the auth origin in connect-src: %s", jwt)
	}
	dev := contentSecurityPolicy(serverConfig{Auth: authSettings{Mode: "dev", ServerURL: "http://localhost:9090"}})
	if !strings.Contains(dev, "connect-src 'self' https://tilesmn95.lausanne.ch;") {
		t.Fatalf("dev mode never calls the auth server: %s", dev)
	}
	if bad := contentSecurityPolicy(serverConfig{Auth: authSettings{Mode: "jwt", ServerURL: "not a url"}}); !strings.Contains(bad, "connect-src 'self' https://tilesmn95.lausanne.ch;") {
		t.Fatalf("a relative auth URL adds no origin: %s", bad)
	}
	for _, directive := range []string{"script-src 'self'", "object-src 'none'", "frame-ancestors 'none'", "img-src 'self' data: blob: ", "frame-src 'self' blob:"} {
		if !strings.Contains(jwt, directive) {
			t.Fatalf("missing %q in %s", directive, jwt)
		}
	}
}

func TestContentSecurityPolicyFollowsTheMapSource(t *testing.T) {
	lausanne := contentSecurityPolicy(serverConfig{Auth: authSettings{Mode: "dev"}, Frontend: frontendSettings{MapSource: mapSourceLausanne}})
	if !strings.Contains(lausanne, "img-src 'self' data: blob: https://tilesmn95.lausanne.ch;") ||
		!strings.Contains(lausanne, "connect-src 'self' https://tilesmn95.lausanne.ch;") || strings.Contains(lausanne, "geo.admin.ch") {
		t.Fatalf("lausanne: tiles and capabilities of the City only: %s", lausanne)
	}
	swisstopo := contentSecurityPolicy(serverConfig{Auth: authSettings{Mode: "dev"}, Frontend: frontendSettings{MapSource: mapSourceSwisstopo}})
	if !strings.Contains(swisstopo, "img-src 'self' data: blob: https://wmts.geo.admin.ch;") ||
		!strings.Contains(swisstopo, "connect-src 'self';") || strings.Contains(swisstopo, "lausanne") {
		t.Fatalf("swisstopo: its tiles as images only, nothing fetched: %s", swisstopo)
	}
}
