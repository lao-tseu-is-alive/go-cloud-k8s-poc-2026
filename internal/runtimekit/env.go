package runtimekit

import (
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// The authentication modes the processes know of (GOELAND_AUTH_MODE).
const (
	// DefaultAuthMode is the mode when GOELAND_AUTH_MODE is unset.
	DefaultAuthMode = "jwt"
	// AuthModeDev accepts a static development token.
	AuthModeDev = "dev"
	// AuthModeDemo serves the synthetic demo (GLD-085).
	AuthModeDemo = "demo"
)

// EnvOrDefault returns the trimmed value of the variable, or fallback when it
// is unset or blank.
func EnvOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// EnvInt64 reads an integer variable, fallback when unset.
func EnvInt64(name string, fallback int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", name, err)
	}
	return value, nil
}

// EnvInt64InRange reads an integer variable (fallback when unset) and
// requires minimum <= value <= maximum.
func EnvInt64InRange(name string, fallback, minimum, maximum int64) (int64, error) {
	value, err := EnvInt64(name, fallback)
	if err != nil || value < minimum || value > maximum {
		if maximum == math.MaxInt64 {
			return 0, fmt.Errorf("%s must be an integer of at least %d", name, minimum)
		}
		return 0, fmt.Errorf("%s must be between %d and %d", name, minimum, maximum)
	}
	return value, nil
}

// EnvBool reads a boolean (strconv.ParseBool syntax), fallback when unset.
func EnvBool(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", name, err)
	}
	return value, nil
}

// ParseLogLevel reads LOG_LEVEL: debug, info (default), warn or error.
func ParseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}
}

// IsLoopbackHost reports whether host is localhost or a loopback IP address.
func IsLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// DatabaseURLFromEnv builds the PostgreSQL connection string from
// DATABASE_URL or from the individual DB_* variables; it carries a password
// and must never be logged.
func DatabaseURLFromEnv() (string, error) {
	if value := strings.TrimSpace(os.Getenv("DATABASE_URL")); value != "" {
		parsed, err := url.Parse(value)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Host == "" {
			return "", fmt.Errorf("DATABASE_URL is invalid")
		}
		return value, nil
	}
	password := os.Getenv("DB_PASSWORD")
	if password == "" {
		return "", fmt.Errorf("DATABASE_URL or DB_PASSWORD is required")
	}
	result := &url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(EnvOrDefault("DB_HOST", "127.0.0.1"), EnvOrDefault("DB_PORT", "5432")),
		Path:     EnvOrDefault("DB_NAME", "goeland_poc_db"),
		RawQuery: url.Values{"sslmode": []string{EnvOrDefault("DB_SSL_MODE", "prefer")}}.Encode(),
		User:     url.UserPassword(EnvOrDefault("DB_USER", "goeland_poc_db"), password),
	}
	return result.String(), nil
}

// AuthModeFromEnv reads GOELAND_AUTH_MODE, lower-cased, without validating
// it: the commands that only need to know whether they run in dev or demo
// mode use it as is.
func AuthModeFromEnv() string {
	return strings.ToLower(EnvOrDefault("GOELAND_AUTH_MODE", DefaultAuthMode))
}

// PublicURLFromEnv reads GOELAND_PUBLIC_URL without its trailing slash:
// empty, or an absolute http(s) URL.
func PublicURLFromEnv() (string, error) {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("GOELAND_PUBLIC_URL")), "/")
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("GOELAND_PUBLIC_URL must be an absolute http(s) URL")
	}
	return raw, nil
}
