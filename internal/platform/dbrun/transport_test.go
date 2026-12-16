package dbrun

import (
	"strings"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
)

// TestCheckDatabaseTransport covers GLD-108: outside the dev and demo modes
// a remote database must be reached with sslmode=verify-full, unless the
// deployment opts out explicitly.
func TestCheckDatabaseTransport(t *testing.T) {
	const remote = "postgres://app:<db-password>@db.example.ch:5432/goeland"
	cases := []struct {
		name, url, mode, optOut string
		ok                      bool
	}{
		{"verify-full", remote + "?sslmode=verify-full", "jwt", "", true},
		{"require", remote + "?sslmode=require", "jwt", "", false},
		{"verify-ca", remote + "?sslmode=verify-ca", "jwt", "", false},
		{"prefer", remote + "?sslmode=prefer", "jwt", "", false},
		{"disable", remote + "?sslmode=disable", "jwt", "", false},
		{"no sslmode", remote, "jwt", "", false},
		{"loopback", "postgres://app:<db-password>@127.0.0.1:5432/goeland?sslmode=disable", "jwt", "", true},
		{"localhost", "postgres://app:<db-password>@localhost:5432/goeland?sslmode=prefer", "jwt", "", true},
		{"unix socket", "postgres://app@/goeland?host=/var/run/postgresql", "jwt", "", true},
		{"a remote fallback host", "postgres://app:<db-password>@127.0.0.1:5432,db.example.ch:5432/goeland?sslmode=disable", "jwt", "", false},
		{"dev mode", remote + "?sslmode=disable", "dev", "", true},
		{"demo mode", remote + "?sslmode=disable", envconf.AuthModeDemo, "", true},
		{"explicit opt-out", remote + "?sslmode=require", "jwt", "true", true},
		{"opt-out false", remote + "?sslmode=require", "jwt", "false", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PGSSLMODE", "")
			t.Setenv(DBInsecureTransportEnv, tc.optOut)
			err := CheckDatabaseTransport(tc.url, tc.mode)
			if (err == nil) != tc.ok {
				t.Fatalf("want ok=%v, got %v", tc.ok, err)
			}
			if err != nil && strings.Contains(err.Error(), "<db-password>") {
				t.Fatalf("the error must not carry the password: %v", err)
			}
		})
	}
	t.Setenv(DBInsecureTransportEnv, "maybe")
	if err := CheckDatabaseTransport(remote+"?sslmode=require", "jwt"); err == nil {
		t.Fatal("an opt-out that is not a boolean is refused")
	}
}
