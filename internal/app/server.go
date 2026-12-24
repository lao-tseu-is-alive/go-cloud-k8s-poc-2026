package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"connectrpc.com/vanguard"
	"github.com/jackc/pgx/v5/pgxpool"
	accessmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/access/module"
	actormodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/caseexport"
	caseexportmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/caseexport/module"
	casemodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile/module"
	circulationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/demodata"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	documentmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document/module"
	lettertemplatemodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/lettertemplate/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/mcpserver"
	notificationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification/module"
	orgunitmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/orgunit/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/dbrun"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	portalmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal/module"
	proposalmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/proposal/module"
	retentionmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/retention/module"
	taskmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task/module"
	thingmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/thing/module"
	timelinemodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

const maxRequestBodyBytes = 8 << 20 // 8 MiB

// authScopes are granted to every authenticated caller in this POC.
var authScopes = []string{"goeland:read", "goeland:write"}

// application holds the shared resources for the Goéland server.
type application struct {
	pool    *pgxpool.Pool
	handler http.Handler
	log     *slog.Logger
	// exports builds the case export archives; serve runs its worker.
	exports *caseexport.Service
	// notifier mails the notifications (GLD-102); serve runs its sender.
	notifier *notificationmodule.Module
	// outbox delivers the outbox events to the consumers (GLD-028); serve runs it.
	outbox *outbox.Worker
	// orphans destroys the uploads never attached to a document or a letter template (GLD-045); serve runs it.
	orphans *document.OrphanCollector
	// metrics is served by serve on the metrics listener (GLD-010).
	metrics http.Handler
}

// newApplication opens the pool, waits for the database, migrates or verifies
// the schema, wires every module onto a single shared Vanguard transcoder with
// the out-of-proto routes, the probes, /config, the MCP endpoint and the SPA
// behind the middleware chain, and returns a ready application.
func newApplication(ctx context.Context, config serverConfig, log *slog.Logger) (*application, error) {
	pool, err := dbrun.OpenPool(ctx, config.DB.URL, config.DB.MaxConnections, observability.NewQueryTracer())
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			pool.Close()
		}
	}()
	if err := dbrun.WaitForDatabase(ctx, pool.Ping, config.DB.ConnectTimeout, log); err != nil {
		return nil, err
	}
	if err := prepareDatabase(ctx, &config, pool, log); err != nil {
		return nil, err
	}

	verifier, err := buildRecordingVerifier(config, pool, log)
	if err != nil {
		return nil, err
	}

	// Blob store for uploaded document files: the local directory, or an S3
	// bucket reading the local files stored before (GLD-020).
	blobStore, err := buildBlobStore(ctx, config.Storage, log)
	if err != nil {
		return nil, err
	}
	logDisposalMode(log, config.DisposalEnabled)

	coreMod, worker, notifyMod, err := buildCoreAndNotifications(ctx, config, pool, verifier, log)
	if err != nil {
		return nil, err
	}
	docMod, err := documentmodule.New(ctx, documentmodule.Config{RequestTimeout: config.HTTP.RequestTimeout, MaxUploadBytes: config.Storage.MaxUploadBytes}, documentmodule.Deps{
		Pool:        pool,
		Verifier:    verifier,
		CoreService: coreMod.Service(),
		BlobStore:   blobStore,
		Logger:      log,
	})
	if err != nil {
		return nil, fmt.Errorf("document module: %w", err)
	}
	orphans, err := document.NewOrphanCollector(pool, blobStore, document.OrphanConfig{
		TTL: config.Storage.OrphanUploadTTL, ScanInterval: config.Storage.OrphanScanInterval,
	}, log)
	if err != nil {
		return nil, fmt.Errorf("orphan upload collector: %w", err)
	}
	domain, err := buildDomainModules(ctx, config, moduleDeps{
		pool: pool, verifier: verifier, coreSvc: coreMod.Service(), docSvc: docMod.Service(), store: blobStore, log: log,
	})
	if err != nil {
		return nil, err
	}

	// Bundle mode: one transcoder for every module (buildTranscoder).
	exportMod := domain.export
	transcoder, serviceNames, routes, err := buildTranscoder(append([]bundledModule{coreMod, docMod, notifyMod}, domain.all...))
	if err != nil {
		return nil, err
	}
	requestMetrics, metrics, err := buildMetrics(pool, backlogCollector{core: coreMod.Service(), exports: exportMod.Service(), notifications: notifyMod.Service(), log: log}, routes, serviceNames, log)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", observability.HealthHandler)
	mux.HandleFunc("GET /readiness", observability.ReadinessHandler(pool))
	mux.HandleFunc("GET /goAppInfo", appInfoHandler)
	mux.HandleFunc("GET /config", frontendConfigHandler(config))

	// The routes outside the proto contract (uploads, contents, archive
	// download), each mounted by its module with its own bearer check.
	if err := mountModuleRoutes(mux, docMod, domain); err != nil {
		return nil, err
	}

	httpserver.MountTranscoder(mux, transcoder, routes, serviceNames, maxRequestBodyBytes)
	// The agent endpoint of the demo (GLD-097), when enabled.
	mountAgentEndpoint(mux, config, log)

	// Serve the embedded Vuetify frontend (SPA fallback to index.html).
	if config.spa != nil {
		mux.Handle("/", httpserver.SPA(config.spa))
	}

	log.Info("registered services", "services", serviceNames)

	cleanup = false
	return &application{
		pool: pool,
		handler: httpserver.Recover(log, httpserver.Tracing(httpserver.RequestID(httpserver.RequestLog(log,
			httpserver.SecurityHeaders(contentSecurityPolicy(config), requestMetrics.Middleware(mux)))))),
		log:      log,
		exports:  exportMod.Service(),
		notifier: notifyMod,
		outbox:   worker,
		orphans:  orphans,
		metrics:  metrics,
	}, nil
}

// buildCoreAndNotifications builds the notifications (GLD-102), then the core
// module and the outbox worker that delivers to their consumer.
func buildCoreAndNotifications(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier *core.RecordingVerifier, log *slog.Logger) (*coremodule.Module, *outbox.Worker, *notificationmodule.Module, error) {
	notifyMod, err := buildNotificationModule(ctx, config, pool, verifier, log)
	if err != nil {
		return nil, nil, nil, err
	}
	coreMod, worker, err := buildCoreModule(ctx, config, pool, verifier, log, notifyMod.Consumer())
	if err != nil {
		return nil, nil, nil, err
	}
	return coreMod, worker, notifyMod, nil
}

// buildCoreModule builds the core module and the outbox worker it reports
// on; a role granted or revoked through this process takes effect at once.
func buildCoreModule(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier *core.RecordingVerifier, log *slog.Logger, consumers ...outbox.Consumer) (*coremodule.Module, *outbox.Worker, error) {
	coreMod, err := coremodule.New(ctx, coremodule.Config{RequestTimeout: config.HTTP.RequestTimeout}, coremodule.Deps{
		Pool:     pool,
		Verifier: verifier,
		Logger:   log,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("core module: %w", err)
	}
	coreMod.Service().OnRolesChanged(verifier.ForgetRoles)
	worker, err := buildOutboxWorker(config.Outbox, pool, log, consumers...)
	if err != nil {
		return nil, nil, err
	}
	coreMod.Service().UseOutboxWorker(worker)
	return coreMod, worker, nil
}

// logDisposalMode states at startup whether executing an elimination
// bordereau destroys records (GLD-077) or is only simulated.
func logDisposalMode(log *slog.Logger, enabled bool) {
	if enabled {
		log.Warn("elimination ENABLED: executing an approved elimination bordereau irreversibly erases cases and destroys files (GOELAND_DISPOSAL_ENABLED=true)")
		return
	}
	log.Info("elimination disabled: elimination bordereaux can only be simulated (set GOELAND_DISPOSAL_ENABLED=true to enable)")
}

// mountAgentEndpoint serves the MCP endpoint of the demo (GLD-097) when
// GOELAND_MCP_ENABLED is set, which loadConfig only allows in demo mode.
func mountAgentEndpoint(mux *http.ServeMux, config serverConfig, log *slog.Logger) {
	if config.Demo.MCPEnabled {
		mcpserver.Mount(mux, config.Frontend.PublicURL, config.Demo.dataset, log)
	}
}

// mountModuleRoutes mounts the routes the modules serve outside the
// transcoder: the document upload and content, the citizen's upload and
// download (GLD-086), the case export archive download (GLD-029), the letter of
// a template version and the PDF of a document (GLD-119).
func mountModuleRoutes(mux *http.ServeMux, docMod *documentmodule.Module, domain domainModules) error {
	if err := docMod.MountHTTP(mux); err != nil {
		return err
	}
	if err := domain.portal.MountHTTP(mux); err != nil {
		return err
	}
	domain.export.MountHTTP(mux)
	domain.letters.MountHTTP(mux)
	return nil
}

// buildTranscoder aggregates the Vanguard services of every module into ONE
// transcoder (bundle mode), and returns it with the names of the services and
// their REST routes.
func buildTranscoder(modules []bundledModule) (http.Handler, []string, []httpserver.Route, error) {
	var services []*vanguard.Service
	var serviceNames []string
	for _, m := range modules {
		services = append(services, m.VanguardServices()...)
		serviceNames = append(serviceNames, m.ServiceNames()...)
	}
	transcoder, err := vanguard.NewTranscoder(services, vanguard.WithCodec(rpckit.NewStrictJSONCodec))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("build shared transcoder: %w", err)
	}
	routes, err := httpserver.RESTRoutes(serviceNames)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read REST bindings: %w", err)
	}
	return transcoder, serviceNames, routes, nil
}

// bundledModule is what the server needs from a domain module to mount it on
// the shared transcoder.
type bundledModule interface {
	VanguardServices() []*vanguard.Service
	ServiceNames() []string
}

// moduleDeps are the shared dependencies of the domain modules.
type moduleDeps struct {
	pool     *pgxpool.Pool
	verifier authadapter.TokenVerifier
	coreSvc  *core.Service
	docSvc   *document.Service
	store    blobstore.Store
	log      *slog.Logger
}

// domainModules are the subject domains, with the three that also serve plain
// HTTP routes.
type domainModules struct {
	// all are every domain module, bundled in the transcoder.
	all []bundledModule
	// export is the case export module (worker and archive download).
	export *caseexportmodule.Module
	// portal is the citizen portal module (uploads and downloads).
	portal *portalmodule.Module
	// letters is the letter template module (letters and PDF downloads).
	letters *lettertemplatemodule.Module
}

// buildDomainModules wires the subject domains (actor, case, thing, org unit,
// timeline, tasks, circulations, access, AI proposals, citizen portal,
// retention, letter templates) on the shared pool, verifier and logger, with the core service,
// document service or blob store each needs, then the case export over their
// services; the export, portal and letter template modules are also returned for
// their worker and plain HTTP routes.
func buildDomainModules(ctx context.Context, config serverConfig, deps moduleDeps) (domainModules, error) {
	pool, verifier, coreSvc, log := deps.pool, deps.verifier, deps.coreSvc, deps.log
	timeout := config.HTTP.RequestTimeout
	actorMod, err := actormodule.New(ctx, actormodule.Config{RequestTimeout: timeout}, actormodule.Deps{Pool: pool, Verifier: verifier, CoreService: coreSvc, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("actor module: %w", err)
	}
	caseMod, err := casemodule.New(ctx, casemodule.Config{RequestTimeout: timeout}, casemodule.Deps{Pool: pool, Verifier: verifier, CoreService: coreSvc, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("case module: %w", err)
	}
	thingMod, err := thingmodule.New(ctx, thingmodule.Config{RequestTimeout: timeout}, thingmodule.Deps{Pool: pool, Verifier: verifier, CoreService: coreSvc, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("thing module: %w", err)
	}
	orgUnitMod, err := orgunitmodule.New(ctx, orgunitmodule.Config{RequestTimeout: timeout}, orgunitmodule.Deps{Pool: pool, Verifier: verifier, CoreService: coreSvc, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("org unit module: %w", err)
	}
	timelineMod, err := timelinemodule.New(ctx, timelinemodule.Config{RequestTimeout: timeout}, timelinemodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("timeline module: %w", err)
	}
	taskMod, err := taskmodule.New(ctx, taskmodule.Config{RequestTimeout: timeout}, taskmodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("task module: %w", err)
	}
	retentionMod, err := retentionmodule.New(ctx, retentionmodule.Config{RequestTimeout: timeout}, retentionmodule.Deps{Pool: pool, Verifier: verifier, Logger: log, BlobStore: deps.store, DisposalEnabled: config.DisposalEnabled})
	if err != nil {
		return domainModules{}, fmt.Errorf("retention module: %w", err)
	}
	circulationMod, err := circulationmodule.New(ctx, circulationmodule.Config{RequestTimeout: timeout}, circulationmodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("circulation module: %w", err)
	}
	accessMod, err := accessmodule.New(ctx, accessmodule.Config{RequestTimeout: timeout}, accessmodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("access module: %w", err)
	}
	proposalMod, err := proposalmodule.New(ctx, proposalmodule.Config{RequestTimeout: timeout}, proposalmodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("proposal module: %w", err)
	}
	portalMod, err := portalmodule.New(ctx, portalmodule.Config{RequestTimeout: timeout, FilingsPerDay: config.Portal.FilingsPerDay, MaxUploadBytes: config.Storage.MaxUploadBytes},
		portalmodule.Deps{Pool: pool, Verifier: verifier, Documents: deps.docSvc, BlobStore: deps.store, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("portal module: %w", err)
	}
	letterMod, err := lettertemplatemodule.New(ctx, lettertemplatemodule.Config{RequestTimeout: timeout, GotenbergURL: config.GotenbergURL},
		lettertemplatemodule.Deps{Pool: pool, Verifier: verifier, Documents: deps.docSvc, BlobStore: deps.store, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("letter template module: %w", err)
	}
	exportMod, err := caseexportmodule.New(ctx, caseexportmodule.Config{
		RequestTimeout: timeout,
		Worker:         caseexport.Config{TTL: config.Export.TTL, PollInterval: config.Export.PollInterval},
	}, caseexportmodule.Deps{
		Pool: pool, Verifier: verifier, BlobStore: deps.store, Logger: log,
		Sources: caseexport.Sources{
			Core: coreSvc, Cases: caseMod.Service(), Timeline: timelineMod.Service(), Tasks: taskMod.Service(),
			Circulations: circulationMod.Service(), Documents: deps.docSvc,
		},
	})
	if err != nil {
		return domainModules{}, fmt.Errorf("case export module: %w", err)
	}
	return domainModules{
		all:    []bundledModule{actorMod, caseMod, thingMod, orgUnitMod, timelineMod, taskMod, circulationMod, accessMod, proposalMod, portalMod, retentionMod, letterMod, exportMod},
		export: exportMod, portal: portalMod, letters: letterMod,
	}, nil
}

// buildRecordingVerifier wraps the auth-mode verifier so every verified caller
// is recorded as an internal USER (GLD-025) and governance and audit can show
// names; wrapping the verifier covers the Connect interceptors and the
// out-of-proto HTTP endpoints alike.
func buildRecordingVerifier(config serverConfig, pool *pgxpool.Pool, log *slog.Logger) (*core.RecordingVerifier, error) {
	base, err := buildTokenVerifier(config.Auth)
	if err != nil {
		return nil, err
	}
	users, err := core.NewPostgresRepository(pool, log)
	if err != nil {
		return nil, fmt.Errorf("user repository: %w", err)
	}
	verifier, err := core.NewRecordingVerifier(base, users, config.Auth.bootstrapAdmins(), log)
	if err != nil {
		return nil, fmt.Errorf("user recording verifier: %w", err)
	}
	return verifier, nil
}

// buildTokenVerifier selects the verifier for the configured auth mode.
func buildTokenVerifier(auth authSettings) (authadapter.TokenVerifier, error) {
	if auth.verifier != nil {
		return auth.verifier, nil
	}
	if auth.Mode == envconf.AuthModeDemo {
		return demodata.PublicSession().Verifier(), nil
	}
	if auth.Mode == "dev" {
		return authadapter.NewDevTokenVerifier(auth.DevToken, authadapter.AuthenticatedUser{
			AppUserID:   auth.DevUserID,
			Email:       auth.DevUserEmail,
			DisplayName: auth.DevDisplayName,
			Scopes:      slices.Clone(authScopes),
		})
	}
	jwtVerifier, err := authadapter.NewJWTVerifier(auth.JWT, authScopes)
	if err != nil {
		return nil, fmt.Errorf("configure JWT verifier: %w", err)
	}
	patVerifier, err := authadapter.NewPatVerifier(auth.ServerURL)
	if err != nil {
		return nil, fmt.Errorf("configure PAT verifier: %w", err)
	}
	return authadapter.NewCompositeVerifier(jwtVerifier, patVerifier)
}

// close releases the database connection pool.
func (a *application) close() { a.pool.Close() }

// serve starts the HTTP server, and the metrics server when metricsListener is
// not nil, and blocks until ctx is cancelled or the HTTP server fails.
func (a *application) serve(ctx context.Context, listener, metricsListener net.Listener, shutdownPeriod time.Duration) error {
	server := &http.Server{
		Handler:           a.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(listener) }()
	// The case export, outbox, notification and orphan upload workers stop with serve; serve waits for them to
	// return (deferred calls run last first: stop, then wait).
	var workers sync.WaitGroup
	defer workers.Wait()
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	workers.Go(func() { a.exports.Run(workerCtx) })
	workers.Go(func() { a.outbox.Run(workerCtx) })
	workers.Go(func() { a.notifier.Run(workerCtx) })
	workers.Go(func() { a.orphans.Run(workerCtx) })
	if metricsListener != nil {
		workers.Go(func() { a.serveMetrics(workerCtx, metricsListener) })
	}

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// ctx is already cancelled here: keep its values but not its cancellation,
		// otherwise the graceful shutdown would expire immediately.
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownPeriod)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}
		err := <-errCh
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// serveMetrics serves the Prometheus metrics until ctx is cancelled (GLD-010).
// Scrapes are short and retried, so the server closes without draining.
func (a *application) serveMetrics(ctx context.Context, listener net.Listener) {
	server := &http.Server{
		Handler:           a.metrics,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.log.Error("metrics server stopped", "error", err)
	}
}

func appInfoHandler(writer http.ResponseWriter, _ *http.Request) {
	observability.WriteJSON(writer, http.StatusOK, map[string]string{
		"app":        version.AppName,
		"version":    version.Version,
		"revision":   version.Revision,
		"build":      version.BuildStamp,
		"repository": version.Repository,
	})
}
