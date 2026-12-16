package app

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/demodata"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// demoSeedTimeout bounds a whole generation.
const demoSeedTimeout = 30 * time.Minute

// demoSeedBaseURL is the base URL of the in-process requests: nothing listens
// on it, the transport hands each request to the handler directly.
const demoSeedBaseURL = "http://demo-seed.invalid"

// authModeSeed is the auth mode of the in-process server of demo-seed: the
// demo users of a Session, never read from the environment.
const authModeSeed = "demo-seed"

// DemoSeed runs `goeland-server demo-seed` and returns the exit code: it
// generates the synthetic demo data (GLD-079, docs/DEMO_SCRIPT.md) through the
// API of a server built in this process for the demo users only, which never
// listens on a network.
func DemoSeed(args []string) int {
	flags := flag.NewFlagSet("demo-seed", flag.ContinueOnError)
	profile := flags.String("profile", demodata.ProfileSmall, "amount of data: "+strings.Join(demodata.Profiles(), ", "))
	lang := flags.String("lang", "fr", "language of the generated texts: "+strings.Join(demodata.Languages(), ", "))
	if err := flags.Parse(args); err != nil {
		return 2
	}
	config, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goeland-server demo-seed configuration error:", err)
		return 1
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: config.LogLevel}))
	log.Info("goeland demo-seed", "app", version.AppName, "version", version.Version, "profile", *profile, "lang", *lang)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, demoSeedTimeout)
	defer cancel()
	report, err := runDemoSeed(ctx, config, demodata.Options{Profile: *profile, Language: *lang}, log)
	if report.Counts != nil {
		report.Print(os.Stdout)
	}
	if err != nil {
		log.Error("demo-seed failed", "error", err)
		return 1
	}
	return 0
}

// runDemoSeed builds the application with the demo users' verifier and their
// administrator bootstrapped, checks that the database is brand new, and
// generates the data through the in-process API. The requests are logged at
// warning level only: thousands of them would drown the report.
func runDemoSeed(ctx context.Context, config serverConfig, opts demodata.Options, log *slog.Logger) (demodata.Report, error) {
	session, err := demodata.NewSession()
	if err != nil {
		return demodata.Report{}, err
	}
	// Whatever the configured auth mode, only the demo users act, and only the
	// demo administrator is bootstrapped (never a dev user made admin).
	config.Auth.Mode, config.Auth.DevUserAdmin = authModeSeed, false
	config.Auth.verifier = session.Verifier()
	config.Auth.BootstrapAdmins = []string{demodata.AdminUserID()}
	quiet := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: max(config.LogLevel, slog.LevelWarn)}))
	app, err := newApplication(ctx, config, quiet)
	if err != nil {
		return demodata.Report{}, err
	}
	defer app.close()
	if err := demodata.EnsureBrandNew(ctx, app.pool); err != nil {
		return demodata.Report{}, err
	}
	clients := session.NewClients(&http.Client{Transport: httpserver.HandlerTransport{Handler: app.handler}}, demoSeedBaseURL)
	ownerURL := config.Demo.ownerURL
	if ownerURL == "" {
		ownerURL = config.DB.URL
	}
	return demodata.Seed(ctx, clients, ownerURL, opts, log)
}

// prepareDatabase migrates or verifies the schema, then, in demo mode, reads
// the demo marker into config or refuses the database (GLD-085).
func prepareDatabase(ctx context.Context, config *serverConfig, pool *pgxpool.Pool, log *slog.Logger) error {
	if err := prepareSchema(ctx, config.DB.Migrate, pool, log); err != nil {
		return err
	}
	if config.Auth.Mode != envconf.AuthModeDemo {
		return nil
	}
	demo, err := demodata.RequireDataset(ctx, pool)
	if err != nil {
		return err
	}
	demo.ResetAt = config.Demo.ResetAt
	config.Demo.dataset = demo
	log.Warn("demo authentication mode: anyone can sign in as a demo user, on this generated demo database only",
		"profile", demo.Profile, "language", demo.Language)
	return nil
}
