package runtimekit

import (
	"crypto/tls"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// DBInsecureTransportEnv names the explicit opt-out of the verified database
// transport (GLD-108), for a deployment whose database link is protected
// otherwise (a private network, a sidecar proxy).
const DBInsecureTransportEnv = "GOELAND_DB_INSECURE_TRANSPORT"

// CheckDatabaseTransport refuses, outside the dev and demo modes, a database
// connection that does not verify the server's certificate and name
// (sslmode=verify-full, GLD-108): the connection carries the records and the
// password, and an unverified TLS link can be intercepted. A database on the
// same machine (loopback or Unix socket) needs no TLS, and
// GOELAND_DB_INSECURE_TRANSPORT=true accepts an unverified connection on
// purpose. The effective settings are read as pgx will use them, PGSSLMODE
// and the fallback hosts included.
func CheckDatabaseTransport(databaseURL, authMode string) error {
	if authMode == AuthModeDev || authMode == AuthModeDemo {
		return nil
	}
	optOut, err := EnvBool(DBInsecureTransportEnv, false)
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
				"outside the dev and demo modes; set %s=true to accept an unverified connection", DBInsecureTransportEnv)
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
	return strings.HasPrefix(host, "/") || IsLoopbackHost(host)
}
