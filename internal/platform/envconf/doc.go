// Package envconf reads the process settings from the environment: trimmed
// values with defaults, integers in range, booleans, the log level, loopback
// hosts, the authentication mode and the public URL (GLD-114). It knows no
// domain: a setting that belongs to one is read by its command with these
// readers.
package envconf
