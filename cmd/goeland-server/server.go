package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/vanguard"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	accessmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/access/module"
	actormodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/actor/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/caseexport"
	caseexportmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/caseexport/module"
	casemodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/casefile/module"
	circulationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/circulation/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/demodata"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/document"
	documentmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/document/module"
	notificationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/notification/module"
	orgunitmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/orgunit/module"
	portalmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/portal/module"
	proposalmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/proposal/module"
	retentionmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/retention/module"
	taskmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/task/module"
	thingmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/thing/module"
	timelinemodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/timeline/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/version"
)

const maxRequestBodyBytes = 8 << 20 // 8 MiB

//go:embed all:goeland-front/dist
var frontendFiles embed.FS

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
	outbox *core.OutboxWorker
	// orphans destroys the uploads never attached to a document (GLD-045); serve runs it.
	orphans *document.OrphanCollector
	// metrics is served by serve on the metrics listener (GLD-010).
	metrics http.Handler
}

// newApplication opens the pool, migrates or verifies the schema, wires the core + document
// modules onto a single shared Vanguard transcoder, and returns a ready application.
func newApplication(ctx context.Context, config serverConfig, log *slog.Logger) (*application, error) {
	pool, err := openPool(ctx, config.DatabaseURL, config.MaxConnections)
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			pool.Close()
		}
	}()
	if err := waitForDatabase(ctx, pool.Ping, config.DBConnectTimeout, log); err != nil {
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
	blobStore, err := buildBlobStore(ctx, config, log)
	if err != nil {
		return nil, err
	}
	logDisposalMode(log, config.DisposalEnabled)

	coreMod, outbox, notifyMod, err := buildCoreAndNotifications(ctx, config, pool, verifier, log)
	if err != nil {
		return nil, err
	}
	docMod, err := documentmodule.New(ctx, documentmodule.Config{RequestTimeout: config.RequestTimeout}, documentmodule.Deps{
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
		TTL: config.OrphanUploadTTL, ScanInterval: config.OrphanScanInterval,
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

	// Bundle mode: aggregate every module's Vanguard services into ONE transcoder.
	exportMod := domain.export
	modules := append([]bundledModule{coreMod, docMod, notifyMod}, domain.all...)
	var services []*vanguard.Service
	var serviceNames []string
	for _, m := range modules {
		services = append(services, m.VanguardServices()...)
		serviceNames = append(serviceNames, m.ServiceNames()...)
	}
	transcoder, err := vanguard.NewTranscoder(services, vanguard.WithCodec(core.NewStrictJSONCodec))
	if err != nil {
		return nil, fmt.Errorf("build shared transcoder: %w", err)
	}

	requestMetrics, metrics, err := buildMetrics(pool, coreMod.Service(), exportMod.Service(), serviceNames, log)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /readiness", readinessHandler(pool))
	mux.HandleFunc("GET /goAppInfo", appInfoHandler)
	mux.HandleFunc("GET /config", frontendConfigHandler(config))

	// Binary upload/download live OUTSIDE the proto contract (metadata-first):
	// the client uploads bytes here, then calls CreateDocument (or
	// AddDocumentVersion) with the returned content_blob_id. These literal paths
	// are more specific than the "/api/" transcoder subtree, so http.ServeMux
	// routes them here first. They carry their own bearer-token and scope check
	// since they bypass the Connect interceptor, and their own (larger) body cap
	// for file payloads.
	mux.Handle("POST /api/documents/upload",
		httpAuthMiddleware(verifier, log, core.ScopeWrite, http.MaxBytesHandler(uploadHandler(docMod.Service(), log), config.MaxUploadBytes)))
	mux.Handle("GET /api/documents/{id}/content",
		httpAuthMiddleware(verifier, log, core.ScopeRead, contentHandler(docMod.Service(), blobStore, log)))
	mux.Handle("GET /api/case-exports/{id}/content",
		httpAuthMiddleware(verifier, log, core.ScopeRead, exportContentHandler(exportMod.Service(), log)))
	// The citizen's upload and download on the portal (GLD-086): a citizen's
	// token only, its own requests only.
	mux.Handle("POST /api/portal/uploads",
		httpAuthMiddleware(verifier, log, core.ScopePortal, http.MaxBytesHandler(portalUploadHandler(docMod.Service(), domain.portal, log), config.MaxUploadBytes)))
	mux.Handle("GET /api/portal/documents/{version_id}/content",
		httpAuthMiddleware(verifier, log, core.ScopePortal, portalContentHandler(domain.portal.Service(), domain.portal, blobStore, log)))

	mountTranscoder(mux, transcoder, requestMetrics.routes, serviceNames)
	// The agent endpoint of the demo (GLD-097), when enabled.
	mountMCP(mux, config, log)

	// Serve the embedded Vuetify frontend (SPA fallback to index.html).
	frontendFS, err := fs.Sub(frontendFiles, "goeland-front/dist")
	if err != nil {
		return nil, fmt.Errorf("sub-filesystem for frontend: %w", err)
	}
	mux.Handle("/", spaHandler(http.FileServer(http.FS(frontendFS)), frontendFS))

	log.Info("registered services", "services", serviceNames)

	cleanup = false
	return &application{
		pool: pool,
		handler: recoverMiddleware(log, tracingMiddleware(requestIDMiddleware(requestLogMiddleware(log,
			securityHeadersMiddleware(contentSecurityPolicy(config), requestMetrics.middleware(mux)))))),
		log:      log,
		exports:  exportMod.Service(),
		notifier: notifyMod,
		outbox:   outbox,
		orphans:  orphans,
		metrics:  metrics,
	}, nil
}

// buildCoreAndNotifications builds the notifications (GLD-102), then the core
// module and the outbox worker that delivers to their consumer.
func buildCoreAndNotifications(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier *core.RecordingVerifier, log *slog.Logger) (*coremodule.Module, *core.OutboxWorker, *notificationmodule.Module, error) {
	notifyMod, err := buildNotificationModule(ctx, config, pool, verifier, log)
	if err != nil {
		return nil, nil, nil, err
	}
	coreMod, outbox, err := buildCoreModule(ctx, config, pool, verifier, log, notifyMod.Consumer())
	if err != nil {
		return nil, nil, nil, err
	}
	return coreMod, outbox, notifyMod, nil
}

// buildCoreModule builds the core module and the outbox worker it reports
// on; a role granted or revoked through this process takes effect at once.
func buildCoreModule(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier *core.RecordingVerifier, log *slog.Logger, consumers ...core.OutboxConsumer) (*coremodule.Module, *core.OutboxWorker, error) {
	coreMod, err := coremodule.New(ctx, coremodule.Config{RequestTimeout: config.RequestTimeout}, coremodule.Deps{
		Pool:     pool,
		Verifier: verifier,
		Logger:   log,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("core module: %w", err)
	}
	coreMod.Service().OnRolesChanged(verifier.ForgetRoles)
	outbox, err := buildOutboxWorker(config, pool, log, consumers...)
	if err != nil {
		return nil, nil, err
	}
	coreMod.Service().UseOutboxWorker(outbox)
	return coreMod, outbox, nil
}

// mountTranscoder mounts the shared Vanguard transcoder. It serves BOTH the
// Connect/gRPC RPC paths (/goeland.v1.<Service>/<Method>) and the REST bindings
// declared via google.api.http (/api/...), on those explicit prefixes so the
// embedded SPA can own "/" as the catch-all fallback. REST query parameters
// are checked against the request messages first (GLD-043).
func mountTranscoder(mux *http.ServeMux, transcoder http.Handler, routes []restRoute, serviceNames []string) {
	transcoderHandler := http.MaxBytesHandler(transcoder, maxRequestBodyBytes)
	mux.Handle("/api/", unknownQueryParamsMiddleware(routes, transcoderHandler))
	for _, name := range serviceNames {
		mux.Handle("/"+name+"/", transcoderHandler)
	}
}

// waitForDatabase pings the database until it answers, retrying with a growing
// delay (0.5s doubling up to 5s) for at most timeout: in Kubernetes a pod often
// starts before its database accepts connections. A zero timeout makes a single
// attempt. It stops early when ctx is cancelled.
func waitForDatabase(ctx context.Context, ping func(context.Context) error, timeout time.Duration, log *slog.Logger) error {
	deadline := time.Now().Add(timeout)
	delay := 500 * time.Millisecond
	for attempt := 1; ; attempt++ {
		err := ping(ctx)
		if err == nil {
			return nil
		}
		if time.Now().Add(delay).After(deadline) {
			return fmt.Errorf("ping database: %w", err)
		}
		log.Warn("database not reachable yet, retrying", "attempt", attempt, "retry_in", delay.String(), "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("ping database: %w", ctx.Err())
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
}

// spaHandler serves static assets from the embedded frontend FS and falls back to
// index.html for any path that does not match an embedded file, enabling client-side
// routing in the Vuetify SPA.
func spaHandler(fileServer http.Handler, frontendFS fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fileServer.ServeHTTP(w, r)
			return
		}
		// Serve the file when it exists in the embedded FS; otherwise fall back
		// to index.html so the SPA router can handle the route client-side.
		if _, err := fs.Stat(frontendFS, r.URL.Path[1:]); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	}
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

// domainModules are the subject domains, with the two that also serve plain
// HTTP routes.
type domainModules struct {
	// all are every domain module, bundled in the transcoder.
	all []bundledModule
	// export is the case export module (worker and archive download).
	export *caseexportmodule.Module
	// portal is the citizen portal module (uploads and downloads).
	portal *portalmodule.Module
}

// buildDomainModules wires the subject domains that share the same
// dependencies (pool, verifier, core service, logger): actor, case, thing,
// org unit, the case timeline, tasks, circulations, access, the AI
// proposals and the citizen portal, then the case
// export over their services; the export and portal modules are also
// returned for their worker and plain HTTP routes.
func buildDomainModules(ctx context.Context, config serverConfig, deps moduleDeps) (domainModules, error) {
	pool, verifier, coreSvc, log := deps.pool, deps.verifier, deps.coreSvc, deps.log
	timeout := config.RequestTimeout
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
	portalMod, err := portalmodule.New(ctx, portalmodule.Config{RequestTimeout: timeout, FilingsPerDay: config.PortalFilingsPerDay}, portalmodule.Deps{Pool: pool, Verifier: verifier, Logger: log})
	if err != nil {
		return domainModules{}, fmt.Errorf("portal module: %w", err)
	}
	exportMod, err := caseexportmodule.New(ctx, caseexportmodule.Config{
		RequestTimeout: timeout,
		Worker:         caseexport.Config{TTL: config.ExportTTL, PollInterval: config.ExportPollInterval},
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
		all:    []bundledModule{actorMod, caseMod, thingMod, orgUnitMod, timelineMod, taskMod, circulationMod, accessMod, proposalMod, portalMod, retentionMod, exportMod},
		export: exportMod, portal: portalMod,
	}, nil
}

// buildRecordingVerifier wraps the auth-mode verifier so every verified caller
// is recorded as an internal USER (GLD-025) and governance and audit can show
// names; wrapping the verifier covers the Connect interceptors and the
// out-of-proto HTTP endpoints alike.
func buildRecordingVerifier(config serverConfig, pool *pgxpool.Pool, log *slog.Logger) (*core.RecordingVerifier, error) {
	base, err := buildTokenVerifier(config)
	if err != nil {
		return nil, err
	}
	users, err := core.NewPostgresRepository(pool, log)
	if err != nil {
		return nil, fmt.Errorf("user repository: %w", err)
	}
	verifier, err := core.NewRecordingVerifier(base, users, config.bootstrapAdmins(), log)
	if err != nil {
		return nil, fmt.Errorf("user recording verifier: %w", err)
	}
	return verifier, nil
}

// buildTokenVerifier selects the verifier for the configured auth mode.
func buildTokenVerifier(config serverConfig) (authadapter.TokenVerifier, error) {
	if config.tokenVerifier != nil {
		return config.tokenVerifier, nil
	}
	if config.AuthMode == authModeDemo {
		return demodata.PublicSession().Verifier(), nil
	}
	if config.AuthMode == "dev" {
		return authadapter.NewDevTokenVerifier(config.DevToken, authadapter.AuthenticatedUser{
			AppUserID:   config.DevUserID,
			Email:       config.DevUserEmail,
			DisplayName: config.DevDisplayName,
			Scopes:      slices.Clone(authScopes),
		})
	}
	jwtVerifier, err := authadapter.NewJWTVerifier(config.JWT, authScopes)
	if err != nil {
		return nil, fmt.Errorf("configure JWT verifier: %w", err)
	}
	patVerifier, err := authadapter.NewPatVerifier(config.AuthServerURL)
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

// healthHandler answers that the process is alive; the pool statistics are
// metrics (GLD-010), not public.
func healthHandler(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}

// readinessHandler returns 503 when the database cannot be reached within 2 seconds.
func readinessHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ctx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"status": "not ready"})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ready"})
	}
}

func appInfoHandler(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{
		"app":        version.AppName,
		"version":    version.Version,
		"revision":   version.Revision,
		"build":      version.BuildStamp,
		"repository": version.Repository,
	})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

// maxRequestIDLength bounds a client-supplied X-Request-ID (it is logged and
// stored on every audit_event).
const maxRequestIDLength = 128

// requestIDMiddleware ensures every request has an X-Request-ID and stores it in
// the context (via the shared core key) so the value reaches the service layer and
// is stamped onto every audit_event. A client value is kept only when it is a
// short token of safe characters; otherwise a fresh id replaces it.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		id := request.Header.Get("X-Request-ID")
		if !validRequestID(id) {
			id = uuid.NewString()
		}
		writer.Header().Set("X-Request-ID", id)
		ctx := core.WithRequestID(request.Context(), id)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// validRequestID reports whether a client request id is 1-128 characters of
// letters, digits and "-_.:" (UUIDs, trace ids, ...).
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLength {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:", r)) {
			return false
		}
	}
	return true
}

// statusRecorder captures the response status and byte count for access logging.
// It forwards Flush so Connect/gRPC-Web streaming still works.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// requestLogMiddleware logs method, path, status, bytes and elapsed time per request.
// Note: the authenticated user is intentionally not logged here — it is established
// inside the Connect auth interceptor and is not visible to this outer middleware.
// The operator identity is captured on the audit_event instead.
func requestLogMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(rec, request)
		log.InfoContext(request.Context(), "HTTP request",
			"method", request.Method,
			"path", request.URL.Path,
			"status", rec.status,
			"bytes", rec.bytes,
			"request_id", core.RequestIDFromContext(request.Context()),
			"duration", time.Since(started),
		)
	})
}

// recoverMiddleware catches panics, logs the stack, and returns a 500 JSON response.
func recoverMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Error("HTTP panic", "panic", recovered, "request_id", core.RequestIDFromContext(request.Context()), "stack", string(debug.Stack()))
				writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
		}()
		next.ServeHTTP(writer, request)
	})
}
