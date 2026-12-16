package integration

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// TestRuntimeRoleIsLimitedToRows covers GLD-046: the role granted by
// GrantRuntimeRole reads and writes rows, deletes only from the listed tables,
// and can neither change the schema, nor touch the immutability triggers, nor
// record a migration; the schema check sees it up to date and not an owner.
func TestRuntimeRoleIsLimitedToRows(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	dsn := coretest.TestDatabaseURL(t, "DB integration tests")
	runtime, err := pgxpool.New(ctx, coretest.RuntimeRoleURL(t, env.pool, dsn))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)

	allowed := []string{
		`SELECT count(*) FROM audit_event`,
		`UPDATE case_file SET title = title WHERE false`,
		`DELETE FROM outbox_event WHERE false`,
		`DELETE FROM case_type_default_grant WHERE false`,
		`SELECT pg_notify('goeland_test', '')`,
	}
	for _, sql := range allowed {
		if _, err := runtime.Exec(ctx, sql); err != nil {
			t.Errorf("runtime role should run %q: %v", sql, err)
		}
	}
	refused := []string{
		`DELETE FROM case_file WHERE false`,
		`DELETE FROM audit_event WHERE false`,
		`TRUNCATE outbox_event`,
		`ALTER TABLE audit_event DISABLE TRIGGER ALL`,
		`DROP TRIGGER trg_audit_event_append_only ON audit_event`,
		`CREATE TABLE goeland_rt_probe (i int)`,
		`INSERT INTO schema_migrations (version) VALUES ('9999')`,
		`UPDATE audit_event SET reason = reason WHERE false`,
		`UPDATE access_audit_event SET outcome = outcome WHERE false`,
		`UPDATE reference_change SET reason = reason WHERE false`,
	}
	for _, sql := range refused {
		_, err := runtime.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("runtime role must be refused %q (insufficient_privilege), got %v", sql, err)
		}
	}

	assertRuntimeCannotDispose(t, env, runtime)

	if pending, err := coremodule.PendingMigrations(ctx, runtime); err != nil || len(pending) != 0 {
		t.Fatalf("the runtime role sees an up-to-date schema: %v (%v)", pending, err)
	}
	if can, err := coremodule.CanAlterSchema(ctx, runtime); err != nil || can {
		t.Fatalf("the runtime role cannot alter the schema: %v (%v)", can, err)
	}
	if can, err := coremodule.CanAlterSchema(ctx, env.pool); err != nil || !can {
		t.Fatalf("the test owner can: %v (%v)", can, err)
	}
	if err := coremodule.GrantRuntimeRole(ctx, env.pool, "goeland_rt_missing_role"); err == nil {
		t.Fatal("granting a role that does not exist fails")
	}
}

// assertRuntimeCannotDispose covers GLD-105: declaring goeland.disposal does
// not let the runtime role change a validated timeline entry, and the schema
// owner's eliminate_case_records refuses a case outside an approved elimination.
func assertRuntimeCannotDispose(t *testing.T, env *testEnv, runtime *pgxpool.Pool) {
	t.Helper()
	ctx := env.ctx
	c := openCase(t, env, "Élimination interdite "+uniqueToken())
	entry := addEntry(t, env, timeline.CreateInput{CaseID: c.ID, Type: timeline.TypeComment, Title: "Note", Body: "Texte probant"})
	if _, _, err := env.timelineSvc.Validate(ctx, entry.ID, testOperator, ""); err != nil {
		t.Fatalf("validate: %v", err)
	}
	inDisposal := func(sql string, args ...any) error {
		tx, err := runtime.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('goeland.disposal', 'on', true)`); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, sql, args...)
		return err
	}
	var pgErr *pgconn.PgError
	err := inDisposal(`UPDATE case_timeline_entry SET body = '' WHERE id = $1`, entry.ID)
	if !errors.As(err, &pgErr) || pgErr.Code != "23000" {
		t.Errorf("the runtime role must not blank a validated entry, even declaring a disposal: %v", err)
	}
	err = inDisposal(`SELECT eliminate_case_records($1, '{}'::uuid[], 'x')`, c.ID)
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("eliminate_case_records must refuse a case outside an approved elimination: %v", err)
	}
}

// TestRuntimeRoleGrantsConcurrently covers concurrent grants and cleanups on
// one database, as test packages running in parallel do: GRANT ... ON ALL
// TABLES rewrites the same catalog rows for every role, and without the
// schema lock PostgreSQL refused one with "tuple concurrently updated".
func TestRuntimeRoleGrantsConcurrently(t *testing.T) {
	env := newTestEnv(t)
	dsn := coretest.TestDatabaseURL(t, "DB integration tests")
	const workers = 8
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t.Run(fmt.Sprintf("role-%d", i), func(t *testing.T) {
				coretest.RuntimeRoleURL(t, env.pool, dsn)
			})
		}()
	}
	wg.Wait()
}
