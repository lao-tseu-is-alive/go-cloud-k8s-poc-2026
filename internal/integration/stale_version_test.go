package integration

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// recordVersion reads a subject's record_metadata.version.
func recordVersion(t *testing.T, env *testEnv, id uuid.UUID) int32 {
	t.Helper()
	var v int32
	if err := env.pool.QueryRow(env.ctx, `SELECT version FROM record_metadata WHERE subject_id = $1`, id).Scan(&v); err != nil {
		t.Fatalf("read version: %v", err)
	}
	return v
}

// TestStaleEditIsRefused covers GLD-106: an edit moves the record's version,
// and an edit based on the version it replaced answers ErrStaleVersion
// without changing anything; an edit without an expected version still
// applies (last write wins, the former behaviour).
func TestStaleEditIsRefused(t *testing.T) {
	env := newTestEnv(t)
	c, _, err := env.caseSvc.Create(env.ctx, caseInput("Concurrence "+uniqueToken(), 0))
	if err != nil {
		t.Fatalf("create case: %v", err)
	}
	read := recordVersion(t, env, c.ID)

	first, _, err := env.caseSvc.Update(env.ctx, c.ID, casefile.UpdateInput{Title: "Première " + uniqueToken(), OperatorID: testOperator, ExpectedVersion: &read})
	if err != nil {
		t.Fatalf("first edit: %v", err)
	}
	if got := recordVersion(t, env, c.ID); got != read+1 {
		t.Fatalf("an edit moves the version: %d after %d", got, read)
	}
	if _, _, err := env.caseSvc.Update(env.ctx, c.ID, casefile.UpdateInput{Title: "Seconde", OperatorID: testOperator, ExpectedVersion: &read}); !errors.Is(err, apperr.ErrStaleVersion) {
		t.Fatalf("an edit based on a replaced version: want ErrStaleVersion, got %v", err)
	}
	if got, _ := env.caseSvc.Get(env.ctx, c.ID); got.Title != first.Title || recordVersion(t, env, c.ID) != read+1 {
		t.Fatalf("a refused edit changes nothing: %q", got.Title)
	}
	if _, _, err := env.caseSvc.Update(env.ctx, c.ID, casefile.UpdateInput{Title: "Sans version", OperatorID: testOperator}); err != nil {
		t.Fatalf("an edit without an expected version applies: %v", err)
	}

	a := newActor(t, env)
	stale := recordVersion(t, env, a.ID)
	name := "Bureau renommé"
	if _, _, err := env.actorSvc.Update(env.ctx, a.ID, actor.UpdateInput{DisplayName: &name, OperatorID: testOperator, ExpectedVersion: &stale}); err != nil {
		t.Fatalf("actor edit: %v", err)
	}
	if _, _, err := env.actorSvc.Update(env.ctx, a.ID, actor.UpdateInput{DisplayName: &name, OperatorID: testOperator, ExpectedVersion: &stale}); !errors.Is(err, apperr.ErrStaleVersion) {
		t.Fatalf("stale actor edit: want ErrStaleVersion, got %v", err)
	}
}
