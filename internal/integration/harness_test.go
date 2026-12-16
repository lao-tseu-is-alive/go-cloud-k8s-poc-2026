package integration

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/access"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore/filestore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/caseexport"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/orgunit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/proposal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/retention"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/thing"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// testEnv bundles the wired-up services and pool for one integration test.
type testEnv struct {
	ctx      context.Context
	pool     *pgxpool.Pool
	coreRepo *core.PostgresRepository
	coreSvc  *core.Service
	docSvc   *document.Service
	actorSvc *actor.Service
	caseSvc  *casefile.Service
	thingSvc *thing.Service
	// orgUnitSvc is the organizational unit service.
	orgUnitSvc *orgunit.Service
	// circulationSvc is the case circulation service.
	circulationSvc *circulation.Service
	// taskSvc is the case task service.
	taskSvc *task.Service
	// timelineSvc is the case timeline service.
	timelineSvc *timeline.Service
	// accessSvc is the grants and groups service.
	accessSvc *access.Service
	// blobDir is the per-test directory holding uploaded bytes.
	blobDir string
	// exportSvc is the case export service (its worker is driven by the tests).
	exportSvc *caseexport.Service
	// store is the per-test blob store.
	store blobstore.Store
	// proposalSvc is the AI proposal service (GLD-030).
	proposalSvc *proposal.Service
	// retentionSvc is the retention service (GLD-032).
	retentionSvc *retention.Service
}

// newTestEnv connects to the test database named by GOELAND_TEST_DATABASE_URL,
// applies all embedded migrations, and wires the domain services on that pool
// (a per-test file store, disposal enabled). It skips the test when the env var is unset so the default
// `go test ./...` run needs no database.
//
// The DSN must point at a PostgreSQL with the PostGIS, pgcrypto, pg_trgm and
// unaccent extensions available (a plain postgres image without PostGIS will fail
// migration 0001). Example:
//
//	GOELAND_TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/goeland_test?sslmode=disable' \
//	    go test ./internal/integration/...
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	dsn := coretest.TestDatabaseURL(t, "DB integration tests")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	// Migrations are idempotent (bookkeeping in schema_migrations under an advisory
	// lock), so it is safe to apply them at the start of every integration test.
	if err := coremodule.Migrate(ctx, pool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	coreRepo, err := core.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build core repository: %v", err)
	}
	coreSvc, err := core.NewService(coreRepo, log)
	if err != nil {
		t.Fatalf("build core service: %v", err)
	}
	docRepo, err := document.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build document repository: %v", err)
	}
	store, err := filestore.New(t.TempDir())
	if err != nil {
		t.Fatalf("build blob store: %v", err)
	}
	docSvc, err := document.NewService(docRepo, coreSvc, store, log)
	if err != nil {
		t.Fatalf("build document service: %v", err)
	}
	actorRepo, err := actor.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build actor repository: %v", err)
	}
	actorSvc, err := actor.NewService(actorRepo, coreSvc, log)
	if err != nil {
		t.Fatalf("build actor service: %v", err)
	}

	caseRepo, err := casefile.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build case repository: %v", err)
	}
	caseSvc, err := casefile.NewService(caseRepo, coreSvc, log)
	if err != nil {
		t.Fatalf("build case service: %v", err)
	}

	thingRepo, err := thing.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build thing repository: %v", err)
	}
	thingSvc, err := thing.NewService(thingRepo, coreSvc, log)
	if err != nil {
		t.Fatalf("build thing service: %v", err)
	}

	orgUnitRepo, err := orgunit.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build org unit repository: %v", err)
	}
	orgUnitSvc, err := orgunit.NewService(orgUnitRepo, coreSvc, log)
	if err != nil {
		t.Fatalf("build org unit service: %v", err)
	}

	timelineRepo, err := timeline.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build timeline repository: %v", err)
	}
	timelineSvc, err := timeline.NewService(timelineRepo, log)
	if err != nil {
		t.Fatalf("build timeline service: %v", err)
	}

	taskRepo, err := task.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build task repository: %v", err)
	}
	taskSvc, err := task.NewService(taskRepo, log)
	if err != nil {
		t.Fatalf("build task service: %v", err)
	}

	circulationRepo, err := circulation.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("build circulation repository: %v", err)
	}
	circulationSvc, err := circulation.NewService(circulationRepo, log)
	if err != nil {
		t.Fatalf("build circulation service: %v", err)
	}

	accessRepo, err := access.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("access repository: %v", err)
	}
	accessSvc, err := access.NewService(accessRepo, log)
	if err != nil {
		t.Fatalf("access service: %v", err)
	}
	exportSvc, err := caseexport.NewService(pool, store, caseexport.Sources{
		Core: coreSvc, Cases: caseSvc, Timeline: timelineSvc, Tasks: taskSvc, Circulations: circulationSvc, Documents: docSvc,
	}, caseexport.Config{}, log)
	if err != nil {
		t.Fatalf("build case export service: %v", err)
	}
	proposalRepo, err := proposal.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("proposal repository: %v", err)
	}
	proposalSvc, err := proposal.NewService(proposalRepo, log)
	if err != nil {
		t.Fatalf("proposal service: %v", err)
	}
	retentionRepo, err := retention.NewPostgresRepository(pool, log)
	if err != nil {
		t.Fatalf("retention repository: %v", err)
	}
	retentionSvc, err := retention.NewService(retentionRepo.WithBlobStore(store).EnableDisposal(true), log)
	if err != nil {
		t.Fatalf("retention service: %v", err)
	}
	return &testEnv{ctx: ctx, proposalSvc: proposalSvc, retentionSvc: retentionSvc, accessSvc: accessSvc, pool: pool, coreRepo: coreRepo, coreSvc: coreSvc, thingSvc: thingSvc, docSvc: docSvc, actorSvc: actorSvc, caseSvc: caseSvc, orgUnitSvc: orgUnitSvc, timelineSvc: timelineSvc, taskSvc: taskSvc, circulationSvc: circulationSvc, blobDir: store.Root(), exportSvc: exportSvc, store: store}
}

// uniqueToken returns a lowercase, hyphen-free token safe to embed in a title and
// feed to plainto_tsquery('simple', ...) as a single matchable search word.
func uniqueToken() string {
	return "z" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
}
