package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// dbInsecureTransportEnv names the explicit opt-out of the verified database
// transport (GLD-108), for a deployment whose database link is protected
// otherwise (a private network, a sidecar proxy).
const dbInsecureTransportEnv = "GOELAND_DB_INSECURE_TRANSPORT"

// checkDatabaseTransport refuses, outside the dev and demo modes, a database
// connection that does not verify the server's certificate and name
// (sslmode=verify-full, GLD-108): the connection carries the records and the
// password, and an unverified TLS link can be intercepted. A database on the
// same machine (loopback or Unix socket) needs no TLS, and
// GOELAND_DB_INSECURE_TRANSPORT=true accepts an unverified connection on
// purpose. The effective settings are read as pgx will use them, PGSSLMODE
// and the fallback hosts included.
func checkDatabaseTransport(databaseURL, authMode string) error {
	if authMode == "dev" || authMode == authModeDemo {
		return nil
	}
	optOut, err := envBool(dbInsecureTransportEnv, false)
	if err != nil || optOut {
		return err
	}
	cfg, err := pgconn.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("the database connection settings are invalid: %w", err)
	}
	for _, link := range databaseLinks(cfg) {
		if !localDatabaseHost(link.host) && !verifiedTLS(link.tls) {
			return fmt.Errorf("the database connection must verify the server (sslmode=verify-full, DB_SSL_MODE=verify-full) "+
				"outside the dev and demo modes; set %s=true to accept an unverified connection", dbInsecureTransportEnv)
		}
	}
	return nil
}

// databaseLink is one way pgx may connect: a host and its TLS settings (nil
// without TLS).
type databaseLink struct {
	host string
	tls  *tls.Config
}

// databaseLinks lists the primary connection and its fallbacks (sslmode
// prefer or allow, several hosts).
func databaseLinks(cfg *pgconn.Config) []databaseLink {
	links := []databaseLink{{host: cfg.Host, tls: cfg.TLSConfig}}
	for _, fallback := range cfg.Fallbacks {
		links = append(links, databaseLink{host: fallback.Host, tls: fallback.TLSConfig})
	}
	return links
}

// verifiedTLS is true for the settings of sslmode=verify-full: TLS that checks
// the certificate chain and the server name.
func verifiedTLS(config *tls.Config) bool {
	return config != nil && !config.InsecureSkipVerify && config.ServerName != ""
}

// localDatabaseHost is true for a Unix socket or a loopback host.
func localDatabaseHost(host string) bool {
	if strings.HasPrefix(host, "/") || strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// serverAuthMode reads and validates GOELAND_AUTH_MODE, then applies the
// database transport rule of that mode.
func serverAuthMode(databaseURL string) (string, error) {
	authMode := authModeFromEnv()
	if authMode != "jwt" && authMode != "dev" && authMode != authModeDemo {
		return "", fmt.Errorf("GOELAND_AUTH_MODE must be jwt, dev or demo")
	}
	return authMode, checkDatabaseTransport(databaseURL, authMode)
}

// authModeFromEnv reads GOELAND_AUTH_MODE as loadConfig does, for the
// commands that only need to know whether they run in dev or demo mode.
func authModeFromEnv() string {
	return strings.ToLower(strings.TrimSpace(envOrDefault("GOELAND_AUTH_MODE", defaultAuthMode)))
}
