package app

import (
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/dbrun"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
)

// configEnv lists every variable loadConfig reads. setConfigEnv blanks them all
// (an empty value counts as unset) before applying a case, so a developer's
// exported .env never leaks into these tests.
var configEnv = []string{
	"AUTH_SERVER_URL", "DATABASE_URL", "GOELAND_BOOTSTRAP_ADMINS", "DB_HOST", "DB_NAME", "DB_PASSWORD", "DB_PORT", "DB_SSL_MODE", "DB_USER",
	"GOELAND_ALLOW_INSECURE_AUTH_URL", "GOELAND_AUTH_MODE", "GOELAND_BLOB_STORE", "GOELAND_DB_APP_ROLE", "GOELAND_DB_MIGRATE", "GOELAND_DB_CONNECT_TIMEOUT_SECONDS",
	"GOELAND_DB_MAX_CONNECTIONS", "GOELAND_DEV_TOKEN", "GOELAND_DEV_USER_ADMIN", "GOELAND_DEV_USER_EMAIL",
	"GOELAND_DEV_USER_ID", "GOELAND_DEV_USER_NAME", "GOELAND_DISPOSAL_ENABLED", "GOELAND_DOCUMENT_PATH", "GOELAND_GOTENBERG_URL", "GOELAND_GOTENBERG_ALLOW_PLAIN_HTTP", "GOELAND_LISTEN_ADDRESS", "GOELAND_MAP_SOURCE", "GOELAND_MCP_ENABLED", "GOELAND_PUBLIC_URL", "GOELAND_DEMO_RESET_AT", "GOELAND_METRICS_ADDRESS",
	"GOELAND_MAX_UPLOAD_BYTES", "GOELAND_ORPHAN_SCAN_MINUTES", "GOELAND_ORPHAN_UPLOAD_TTL_HOURS", "GOELAND_REQUEST_TIMEOUT_SECONDS", "GOELAND_SHUTDOWN_TIMEOUT_SECONDS", "JWT_ISSUER_ID", "JWT_SECRET", "JWT_AUDIENCE", "LOG_LEVEL", "GOELAND_DB_INSECURE_TRANSPORT",
	"GOELAND_S3_ENDPOINT", "GOELAND_S3_REGION", "GOELAND_S3_BUCKET", "GOELAND_S3_PREFIX", "GOELAND_S3_ACCESS_KEY_ID",
	"GOELAND_S3_SECRET_ACCESS_KEY", "GOELAND_S3_ALLOW_PLAIN_HTTP",
	"GOELAND_PORTAL_MAX_FILINGS_PER_DAY", "GOELAND_OUTBOX_RETENTION_DAYS", "GOELAND_OUTBOX_POLL_SECONDS", "GOELAND_OUTBOX_LOG",
	"GOELAND_EXPORT_TTL_HOURS", "GOELAND_EXPORT_POLL_SECONDS",
	"GOELAND_SMTP_HOST", "GOELAND_SMTP_PORT", "GOELAND_SMTP_USER", "GOELAND_SMTP_PASSWORD", "GOELAND_SMTP_FROM", "GOELAND_NOTIFY_LANG",
	"GOELAND_NOTIFY_SENDER", "GOELAND_NOTIFY_WORKER_ADDRESS",
}

// setConfigEnv blanks the configuration environment, then sets values; a
// database password and the jwt mode secret and issuer placeholders are always
// present unless overridden.
func setConfigEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, name := range configEnv {
		t.Setenv(name, "")
	}
	t.Setenv("DB_PASSWORD", "<db-password>")
	t.Setenv("JWT_SECRET", "<jwt-secret-placeholder>")
	t.Setenv("JWT_ISSUER_ID", "<jwt-issuer-placeholder>")
	for name, value := range values {
		t.Setenv(name, value)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	setConfigEnv(t, nil)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if cfg.HTTP.ListenAddress != defaultListenAddress || cfg.Auth.Mode != "jwt" || cfg.Auth.ServerURL != defaultAuthServerURL ||
		cfg.DB.MaxConnections != defaultMaxConnections || cfg.HTTP.RequestTimeout != defaultRequestTimeout ||
		cfg.HTTP.ShutdownPeriod != defaultShutdownPeriod || cfg.DB.ConnectTimeout != dbrun.DefaultDBConnectTimeout ||
		cfg.Storage.MaxUploadBytes != defaultMaxUploadBytes || cfg.Storage.DocumentPath != defaultDocumentPath ||
		cfg.LogLevel != slog.LevelInfo || cfg.Auth.DevUserID != 1 || cfg.Auth.DevUserAdmin || cfg.HTTP.MetricsAddress != "" || cfg.DisposalEnabled ||
		cfg.Auth.JWT.Issuer != "<jwt-issuer-placeholder>" || cfg.Auth.JWT.Secret == "" || cfg.DB.Migrate != "auto" ||
		cfg.Storage.OrphanUploadTTL != 24*time.Hour || cfg.Storage.OrphanScanInterval != time.Hour || cfg.Storage.Backend != blobStoreFile ||
		cfg.Frontend.MapSource != mapSourceLausanne || cfg.Demo.MCPEnabled || cfg.Frontend.PublicURL != "" || cfg.GotenbergURL != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if !strings.HasPrefix(cfg.DB.URL, "postgres://goeland_poc_db:") || !strings.Contains(cfg.DB.URL, "@127.0.0.1:5432/goeland_poc_db?sslmode=prefer") {
		t.Fatalf("DSN assembled from the DB_* defaults, got a different shape")
	}
}

func TestLoadConfigAcceptsValidSettings(t *testing.T) {
	setConfigEnv(t, map[string]string{
		"DATABASE_URL":                       "postgresql://app@db.internal:5433/goeland?sslmode=require",
		"GOELAND_AUTH_MODE":                  "DEV",
		"GOELAND_DEV_TOKEN":                  "<dev-token>",
		"GOELAND_DEV_USER_ID":                "42",
		"GOELAND_DEV_USER_ADMIN":             "true",
		"GOELAND_LISTEN_ADDRESS":             "0.0.0.0:8080",
		"GOELAND_METRICS_ADDRESS":            "0.0.0.0:9464",
		"GOELAND_DB_CONNECT_TIMEOUT_SECONDS": "0",
		"GOELAND_REQUEST_TIMEOUT_SECONDS":    "30",
		"LOG_LEVEL":                          "debug",
		"AUTH_SERVER_URL":                    "https://auth.example.ch/",
		"GOELAND_DISPOSAL_ENABLED":           "true",
		"GOELAND_DB_MIGRATE":                 "Verify",
		"GOELAND_ORPHAN_UPLOAD_TTL_HOURS":    "72",
		"GOELAND_ORPHAN_SCAN_MINUTES":        "15",
		"GOELAND_MAP_SOURCE":                 " SwissTopo ",
		"GOELAND_GOTENBERG_URL":              "http://127.0.0.1:3000/",
	})
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("valid settings: %v", err)
	}
	if cfg.Auth.Mode != "dev" || cfg.Auth.DevUserID != 42 || !cfg.Auth.DevUserAdmin || cfg.DB.ConnectTimeout != 0 ||
		cfg.HTTP.RequestTimeout != 30*time.Second || cfg.LogLevel != slog.LevelDebug || cfg.HTTP.MetricsAddress != "0.0.0.0:9464" ||
		cfg.Auth.ServerURL != "https://auth.example.ch" || !cfg.DisposalEnabled || cfg.DB.Migrate != "verify" || cfg.DB.URL != "postgresql://app@db.internal:5433/goeland?sslmode=require" ||
		cfg.Storage.OrphanUploadTTL != 72*time.Hour || cfg.Storage.OrphanScanInterval != 15*time.Minute || cfg.Frontend.MapSource != mapSourceSwisstopo || cfg.GotenbergURL != "http://127.0.0.1:3000" {
		t.Fatalf("settings not applied: %+v", cfg)
	}
}

func TestLoadConfigRejectsInvalidSettings(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
		want   string
	}{
		{"no database", map[string]string{"DB_PASSWORD": ""}, "DATABASE_URL or DB_PASSWORD is required"},
		{"bad database url", map[string]string{"DATABASE_URL": "mysql://x/y"}, "DATABASE_URL is invalid"},
		{"unverified remote database", map[string]string{"DATABASE_URL": "postgresql://app@db.internal:5433/goeland?sslmode=require"}, "must verify the server"},
		{"bad listen address", map[string]string{"GOELAND_LISTEN_ADDRESS": "8080"}, "GOELAND_LISTEN_ADDRESS must be host:port"},
		{"bad metrics address", map[string]string{"GOELAND_METRICS_ADDRESS": "9464"}, "GOELAND_METRICS_ADDRESS must be host:port"},
		{"public metrics port", map[string]string{"GOELAND_METRICS_ADDRESS": "0.0.0.0:8080"}, "another port than GOELAND_LISTEN_ADDRESS"},
		{"unknown auth mode", map[string]string{"GOELAND_AUTH_MODE": "basic"}, "GOELAND_AUTH_MODE must be jwt, dev or demo"},
		{"dev without token", map[string]string{"GOELAND_AUTH_MODE": "dev"}, "GOELAND_DEV_TOKEN is required"},
		{"non-integer dev user", map[string]string{"GOELAND_DEV_USER_ID": "u-1"}, "GOELAND_DEV_USER_ID must be an integer"},
		{"pool too large", map[string]string{"GOELAND_DB_MAX_CONNECTIONS": "1001"}, "GOELAND_DB_MAX_CONNECTIONS must be between 1 and 1000"},
		{"db wait too long", map[string]string{"GOELAND_DB_CONNECT_TIMEOUT_SECONDS": "601"}, "between 0 and 600"},
		{"zero request timeout", map[string]string{"GOELAND_REQUEST_TIMEOUT_SECONDS": "0"}, "between 1 and 300"},
		{"zero upload size", map[string]string{"GOELAND_MAX_UPLOAD_BYTES": "0"}, "at least 1"},
		{"zero orphan delay", map[string]string{"GOELAND_ORPHAN_UPLOAD_TTL_HOURS": "0"}, "GOELAND_ORPHAN_UPLOAD_TTL_HOURS must be between 1 and 720"},
		{"orphan scan too rare", map[string]string{"GOELAND_ORPHAN_SCAN_MINUTES": "1441"}, "GOELAND_ORPHAN_SCAN_MINUTES must be between 1 and 1440"},
		{"unknown log level", map[string]string{"LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"not a boolean", map[string]string{"GOELAND_DEV_USER_ADMIN": "yes please"}, "must be a boolean"},
		{"auth url scheme", map[string]string{"AUTH_SERVER_URL": "ftp://auth.example.ch"}, "valid http(s) URL"},
		{"plain http auth url", map[string]string{"AUTH_SERVER_URL": "http://auth.example.ch"}, "must use https outside loopback"},
		{"disposal not exactly true", map[string]string{"GOELAND_DISPOSAL_ENABLED": "1"}, "GOELAND_DISPOSAL_ENABLED must be exactly true or false"},
		{"disposal capitalized", map[string]string{"GOELAND_DISPOSAL_ENABLED": "True"}, "GOELAND_DISPOSAL_ENABLED must be exactly true or false"},
		{"jwt without secret", map[string]string{"JWT_SECRET": ""}, "JWT_SECRET is required in jwt mode"},
		{"jwt issuer too short", map[string]string{"JWT_ISSUER_ID": "short"}, "JWT_ISSUER_ID is required in jwt mode (at least 16 characters)"},
		{"unknown migrate mode", map[string]string{"GOELAND_DB_MIGRATE": "never"}, "GOELAND_DB_MIGRATE must be auto or verify"},
		{"mcp outside demo mode", map[string]string{"GOELAND_MCP_ENABLED": "true"}, "GOELAND_MCP_ENABLED needs GOELAND_AUTH_MODE=demo"},
		{"reset time outside demo mode", map[string]string{"GOELAND_DEMO_RESET_AT": "03:30"}, "GOELAND_DEMO_RESET_AT needs GOELAND_AUTH_MODE=demo"},
		{"relative public url", map[string]string{"GOELAND_PUBLIC_URL": "demo.goeland.io"}, "GOELAND_PUBLIC_URL must be an absolute http(s) URL"},
		{"plain http converter", map[string]string{"GOELAND_GOTENBERG_URL": "http://gotenberg:3000"}, "GOELAND_GOTENBERG_URL must use https outside loopback"},
		{"converter credentials", map[string]string{"GOELAND_GOTENBERG_URL": "https://user@pdf.example.ch"}, "GOELAND_GOTENBERG_URL must be an http(s) URL"},
		{"unknown map source", map[string]string{"GOELAND_MAP_SOURCE": "osm"}, "GOELAND_MAP_SOURCE must be lausanne or swisstopo"},
		{"unknown blob store", map[string]string{"GOELAND_BLOB_STORE": "minio"}, "GOELAND_BLOB_STORE must be file or s3"},
		{"s3 without bucket", s3Env(map[string]string{"GOELAND_S3_BUCKET": ""}), "GOELAND_S3_BUCKET is required when GOELAND_BLOB_STORE=s3"},
		{"s3 without secret", s3Env(map[string]string{"GOELAND_S3_SECRET_ACCESS_KEY": ""}), "GOELAND_S3_SECRET_ACCESS_KEY is required"},
		{"s3 endpoint scheme", s3Env(map[string]string{"GOELAND_S3_ENDPOINT": "garage.example.ch:3900"}), "GOELAND_S3_ENDPOINT must be an http(s) URL"},
		{"s3 plain http", s3Env(map[string]string{"GOELAND_S3_ENDPOINT": "http://garage.example.ch:3900"}), "must use https outside loopback"},
		{"unknown mail language", map[string]string{"GOELAND_NOTIFY_LANG": "it"}, "GOELAND_NOTIFY_LANG must be one of fr, de, en"},
		{"smtp without public url", map[string]string{"GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_SMTP_FROM": "noreply@example.ch"}, "GOELAND_SMTP_HOST needs GOELAND_PUBLIC_URL"},
		{"smtp without sender", map[string]string{"GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_PUBLIC_URL": "https://g.example.ch"}, "GOELAND_SMTP_*: smtp: sender"},
		{"smtp port out of range", map[string]string{"GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_SMTP_PORT": "70000"}, "GOELAND_SMTP_PORT must be between 1 and 65535"},
		{"unknown notification sender", map[string]string{"GOELAND_NOTIFY_SENDER": "cron"}, "GOELAND_NOTIFY_SENDER must be serve or worker"},
		{"smtp password left in serve", map[string]string{"GOELAND_NOTIFY_SENDER": "worker", "GOELAND_SMTP_PASSWORD": "<smtp-password>"}, "GOELAND_SMTP_PASSWORD must not be set when GOELAND_NOTIFY_SENDER=worker"},
		{"too many bootstrap admins", map[string]string{"GOELAND_BOOTSTRAP_ADMINS": strings.Repeat("1,", maxBootstrapAdmins+1)}, "more than 20 user ids"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setConfigEnv(t, c.values)
			if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error containing %q, got %v", c.want, err)
			}
		})
	}
}

func TestAuthServerURLHTTPRules(t *testing.T) {
	cases := []struct {
		url, allow string
		ok         bool
	}{
		{"https://auth.example.ch", "", true},
		{"http://localhost:9090", "", true},
		{"http://127.0.0.1:9090", "", true},
		{"http://[::1]:9090", "", true},
		{"http://auth.internal:9090", "", false},
		{"http://auth.internal:9090", "true", true},
		{"http://localhost.example.ch", "", false},
	}
	for _, c := range cases {
		setConfigEnv(t, map[string]string{"AUTH_SERVER_URL": c.url, "GOELAND_ALLOW_INSECURE_AUTH_URL": c.allow})
		if _, err := authServerURLFromEnv(); (err == nil) != c.ok {
			t.Fatalf("AUTH_SERVER_URL=%s allow=%q: ok=%v, err=%v", c.url, c.allow, c.ok, err)
		}
	}
}

func TestBootstrapAdmins(t *testing.T) {
	setConfigEnv(t, map[string]string{"GOELAND_BOOTSTRAP_ADMINS": " 42 , ,7,"})
	cfg, err := loadConfig()
	if err != nil || !slices.Equal(cfg.Auth.bootstrapAdmins(), []string{"42", "7"}) {
		t.Fatalf("ids trimmed, blanks ignored: %v (%v)", cfg.Auth.BootstrapAdmins, err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "dev", "GOELAND_DEV_TOKEN": "<dev-token>", "GOELAND_DEV_USER_ID": "9", "GOELAND_DEV_USER_ADMIN": "true"})
	cfg, err = loadConfig()
	if err != nil || !slices.Equal(cfg.Auth.bootstrapAdmins(), []string{"9"}) {
		t.Fatalf("the dev administrator is bootstrapped: %v (%v)", cfg.Auth.bootstrapAdmins(), err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_DEV_USER_ID": "9", "GOELAND_DEV_USER_ADMIN": "true"})
	if cfg, _ := loadConfig(); len(cfg.Auth.bootstrapAdmins()) != 0 {
		t.Fatal("GOELAND_DEV_USER_ADMIN has no effect outside dev mode")
	}
}

// TestLoadConfigDemoMode checks that the demo mode needs neither a dev token
// nor the JWT secrets: its tokens are public (GLD-085).
func TestLoadConfigDemoMode(t *testing.T) {
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "Demo", "JWT_SECRET": "", "JWT_ISSUER_ID": ""})
	cfg, err := loadConfig()
	if err != nil || cfg.Auth.Mode != envconf.AuthModeDemo {
		t.Fatalf("demo mode: %q %v", cfg.Auth.Mode, err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "demo", "GOELAND_MCP_ENABLED": "true", "GOELAND_PUBLIC_URL": "https://demo.example.org/", "GOELAND_DEMO_RESET_AT": "3:30"})
	if cfg, err = loadConfig(); err != nil || !cfg.Demo.MCPEnabled || cfg.Frontend.PublicURL != "https://demo.example.org" || cfg.Demo.ResetAt != "03:30" {
		t.Fatalf("demo mode with MCP: %+v %v", cfg, err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "demo", "GOELAND_PUBLIC_URL": "https://demo.example.org", "GOELAND_SMTP_HOST": "smtp.example.org", "GOELAND_SMTP_FROM": "noreply@demo.example.org"})
	if _, err = loadConfig(); err == nil || !strings.Contains(err.Error(), "loopback host in demo mode") {
		t.Fatalf("the demo's mails never leave the machine, got %v", err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "demo", "GOELAND_PUBLIC_URL": "https://demo.example.org", "GOELAND_SMTP_HOST": "127.0.0.1", "GOELAND_SMTP_PORT": "1025", "GOELAND_SMTP_FROM": "noreply@demo.example.org", "GOELAND_NOTIFY_LANG": "DE"})
	if cfg, err = loadConfig(); err != nil || cfg.Notify.SMTP.Port != 1025 || !cfg.Notify.SMTP.Loopback || cfg.Notify.Lang != "de" {
		t.Fatalf("a local mail catcher in demo mode: %+v %v", cfg.Notify.SMTP, err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_AUTH_MODE": "demo", "GOELAND_DEMO_RESET_AT": "25:00"})
	if _, err = loadConfig(); err == nil || !strings.Contains(err.Error(), "GOELAND_DEMO_RESET_AT must be a time of day") {
		t.Fatalf("an invalid reset time is refused, got %v", err)
	}
}

func TestLoadMigrateConfig(t *testing.T) {
	setConfigEnv(t, map[string]string{"GOELAND_DB_APP_ROLE": "goeland_app", "GOELAND_AUTH_MODE": "dev"})
	cfg, err := loadMigrateConfig()
	if err != nil || cfg.AppRole != "goeland_app" || cfg.DB.URL == "" || cfg.DB.ConnectTimeout != dbrun.DefaultDBConnectTimeout {
		t.Fatalf("migrate config: %+v (%v)", cfg.AppRole, err)
	}
	// migrate reads the database subject only: a setting of the server it
	// never uses cannot stop it.
	setConfigEnv(t, map[string]string{"GOELAND_DB_APP_ROLE": "goeland_app", "GOELAND_AUTH_MODE": "dev", "GOELAND_EXPORT_TTL_HOURS": "0"})
	if _, err := loadMigrateConfig(); err != nil {
		t.Fatalf("migrate ignores the server's other settings, got %v", err)
	}
	setConfigEnv(t, map[string]string{"GOELAND_DB_APP_ROLE": "App-Role"})
	if _, err := loadMigrateConfig(); err == nil || !strings.Contains(err.Error(), "GOELAND_DB_APP_ROLE") {
		t.Fatalf("an invalid role name is refused, got %v", err)
	}
}

// s3Env is a valid s3 backend configuration with overrides.
func s3Env(overrides map[string]string) map[string]string {
	values := map[string]string{
		"GOELAND_BLOB_STORE": "S3", "GOELAND_S3_ENDPOINT": "https://s3.example.ch", "GOELAND_S3_REGION": "garage",
		"GOELAND_S3_BUCKET": "goeland", "GOELAND_S3_ACCESS_KEY_ID": "<access-key-id>", "GOELAND_S3_SECRET_ACCESS_KEY": "<secret-access-key>",
	}
	maps.Copy(values, overrides)
	return values
}

func TestLoadConfigS3Backend(t *testing.T) {
	for name, values := range map[string]map[string]string{
		"https":                    s3Env(map[string]string{"GOELAND_S3_PREFIX": "poc/documents"}),
		"loopback http":            s3Env(map[string]string{"GOELAND_S3_ENDPOINT": "http://127.0.0.1:3900"}),
		"plain http when accepted": s3Env(map[string]string{"GOELAND_S3_ENDPOINT": "http://garage.svc:3900", "GOELAND_S3_ALLOW_PLAIN_HTTP": "true"}),
	} {
		t.Run(name, func(t *testing.T) {
			setConfigEnv(t, values)
			cfg, err := loadConfig()
			if err != nil {
				t.Fatalf("valid s3 settings: %v", err)
			}
			if cfg.Storage.Backend != blobStoreS3 || cfg.Storage.S3.Endpoint != values["GOELAND_S3_ENDPOINT"] || cfg.Storage.S3.Bucket != "goeland" ||
				cfg.Storage.S3.Prefix != values["GOELAND_S3_PREFIX"] || cfg.Storage.S3.SecretAccessKey != "<secret-access-key>" {
				t.Fatalf("s3 settings not applied: endpoint %q bucket %q prefix %q", cfg.Storage.S3.Endpoint, cfg.Storage.S3.Bucket, cfg.Storage.S3.Prefix)
			}
		})
	}
}

// TestNotifySenderWorker checks GLD-112: with GOELAND_NOTIFY_SENDER=worker,
// serve holds no relay but announces mailed notifications (`goeland-server notify`
// sends them).
func TestNotifySenderWorker(t *testing.T) {
	setConfigEnv(t, map[string]string{"GOELAND_NOTIFY_SENDER": "WORKER"})
	cfg, err := loadConfig()
	if err != nil || cfg.Notify.Sender != notifySenderWorker || cfg.Notify.SMTP.Host != "" || !cfg.Notify.mailed() {
		t.Fatalf("serve leaves the mails to the worker: %+v %v", cfg, err)
	}
	setConfigEnv(t, nil)
	if cfg, err = loadConfig(); err != nil || cfg.Notify.Sender != notifySenderServe || cfg.Notify.mailed() {
		t.Fatalf("by default serve mails, here without a relay: %q %v", cfg.Notify.Sender, err)
	}

}
