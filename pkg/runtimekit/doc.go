// Package runtimekit holds the building blocks shared by the goeland
// processes, the server (cmd/goeland-server) and the notification mail
// sender (cmd/goeland-notify, GLD-112): the environment readers and their
// rules (database URL and its verified transport, auth mode, public URL, SMTP
// relay and mail language), the database pool, its startup wait and the
// schema check, the probes and the process metrics. It holds no domain logic.
package runtimekit
