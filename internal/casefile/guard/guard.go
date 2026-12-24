package guard

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// StatusClosed is case_file.status for a closed case; casefile.StatusClosed
// is defined from it, so the guard and the lifecycle cannot disagree.
const StatusClosed = 4

// EnsureOpenCaseTx locks the case's governance row (rejecting a locked or
// deleted case) and rejects a closed case (apperr.ErrInvalidState). It guards every
// mutation of what belongs to a case (timeline entries, tasks, circulations,
// AI proposals, portal requests, letters produced from a template); the governance
// lock serializes them with the case status changes, which take it too.
func EnsureOpenCaseTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID) error {
	if _, err := core.EnsureMutableTx(ctx, q, caseID, false); err != nil {
		return err
	}
	var status int16
	err := q.QueryRow(ctx, caseStatusSQL, pgx.NamedArgs{"id": caseID}).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: subject %s is not a case", apperr.ErrNotFound, caseID)
	}
	if err != nil {
		return fmt.Errorf("read case status: %w", err)
	}
	if status == StatusClosed {
		return fmt.Errorf("%w: a closed case must be reopened before it changes", apperr.ErrInvalidState)
	}
	return nil
}

// caseStatusSQL reads a case status (no row: the subject is not a case).
const caseStatusSQL = `
SELECT status FROM case_file
WHERE id = @id;`
