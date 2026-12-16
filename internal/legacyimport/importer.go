package legacyimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
)

// ErrTargetNotEmpty refuses a target that already holds imported data: an
// import always goes into a brand-new database (scripts/import_rebuild.sh).
var ErrTargetNotEmpty = errors.New("the target database already holds imported data; rebuild it first")

// Options control a run.
type Options struct {
	// Apply commits the import; otherwise everything is written and rolled back
	// (a dry run with the real counts and every constraint checked).
	Apply bool
	// StartedBy names who ran the import, recorded on the import batch.
	StartedBy string
	// Logger, when set, receives the progress of the run: each stage and SQL
	// step with its duration, each COPY with its rows and rate, and a heartbeat
	// inside long COPYs (names and counts only, never values); nil is silent.
	Logger *slog.Logger
}

// Importer runs the stages of one import inside one target transaction.
type Importer struct {
	source   *pgxpool.Pool
	tx       pgx.Tx
	batchID  uuid.UUID
	report   *Report
	progress *progress
	now      time.Time
	// subjects holds the ids written so far, so that grants and relationships
	// never point at a subject left out.
	subjects map[uuid.UUID]core.SubjectKind
	// employees are the legacy employee ids imported as users.
	employees map[int64]bool
	// activeEmployees are the active ones; employeeUnits their direct unit.
	activeEmployees map[int64]bool
	employeeUnits   map[int64]int64
	// liveUnits and liveGroups are the units not dissolved and the groups not archived.
	liveUnits  map[uuid.UUID]bool
	liveGroups map[uuid.UUID]bool
	// caseTypes maps a legacy IdTypeAffaire to the imported case type id.
	caseTypes map[int64]uuid.UUID
	// allEmployeeUnits is the direct unit of every employee (active or not);
	// unitParents the parent of each legacy unit.
	allEmployeeUnits map[int64]int64
	unitParents      map[int64]int64
	// unitTypes is the POC type code of each legacy unit.
	unitTypes map[int64]string
	// entries are the imported timeline entries.
	entries map[uuid.UUID]bool
	// thingTypes maps a legacy IdTypeThing to the POC thing type id.
	thingTypes map[int64]uuid.UUID
	// documentTypes maps a legacy document family (IdDocFamily) to the document type id.
	documentTypes map[int64]uuid.UUID
	// caseClosedAt holds the closing date of the closed cases.
	caseClosedAt map[uuid.UUID]time.Time
	// relTypes maps relationship type codes to their ids in the target.
	relTypes map[string]uuid.UUID
}

// stage is one step of the import.
type stage struct {
	name string
	run  func(context.Context, *StageCounts) error
}

// Run imports the source into the target and returns the counts.
func Run(ctx context.Context, source, target *pgxpool.Pool, opts Options) (*Report, error) {
	if err := ensureEmptyTarget(ctx, target); err != nil {
		return nil, err
	}
	var snapshot *time.Time
	if err := source.QueryRow(ctx, snapshotSQL).Scan(&snapshot); err != nil {
		return nil, fmt.Errorf("read the source snapshot date: %w", err)
	}
	tx, err := target.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin import: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	imp := &Importer{
		source: source, tx: tx, report: &Report{}, progress: newProgress(opts.Logger), now: time.Now(),
		subjects: map[uuid.UUID]core.SubjectKind{}, employees: map[int64]bool{}, relTypes: map[string]uuid.UUID{},
		activeEmployees: map[int64]bool{}, employeeUnits: map[int64]int64{}, liveUnits: map[uuid.UUID]bool{},
		liveGroups: map[uuid.UUID]bool{}, caseTypes: map[int64]uuid.UUID{}, caseClosedAt: map[uuid.UUID]time.Time{}, thingTypes: map[int64]uuid.UUID{}, documentTypes: map[int64]uuid.UUID{},
		allEmployeeUnits: map[int64]int64{}, unitParents: map[int64]int64{}, unitTypes: map[int64]string{}, entries: map[uuid.UUID]bool{},
	}
	if err := tx.QueryRow(ctx, insertBatchSQL, pgx.NamedArgs{
		"source_system": SourceSystem, "snapshot_at": snapshot, "started_by": opts.StartedBy,
	}).Scan(&imp.batchID); err != nil {
		return nil, fmt.Errorf("insert import batch: %w", err)
	}
	imp.progress.info("import started", "apply", opts.Apply, "snapshot", snapshot)
	if err := imp.loadRelationshipTypes(ctx); err != nil {
		return nil, err
	}
	if err := imp.runStages(ctx); err != nil {
		return imp.report, err
	}
	if !opts.Apply {
		imp.progress.info("dry run: rolling back")
		return imp.report, nil // rolled back by the deferred Rollback
	}
	done := imp.progress.step("commit")
	if err := tx.Commit(ctx); err != nil {
		return imp.report, fmt.Errorf("commit import: %w", err)
	}
	done()
	// A bulk load leaves the planner without statistics until autovacuum runs:
	// the first requests then get very poor plans (a 10 s timeout was seen).
	done = imp.progress.step("analyze")
	if _, err := target.Exec(ctx, "ANALYZE"); err != nil {
		return imp.report, fmt.Errorf("analyze the target: %w", err)
	}
	done()
	return imp.report, nil
}

// runStages runs every stage in order with the secondary indexes of the bulk
// tables set aside, builds them again, then records the counts on the batch.
func (imp *Importer) runStages(ctx context.Context) error {
	indexes, err := imp.dropSecondaryIndexes(ctx, bulkTables)
	if err != nil {
		return err
	}
	stages := imp.stages()
	for i, s := range stages {
		counts := imp.report.stage(s.name)
		done := imp.progress.step(s.name, "stage", fmt.Sprintf("%d/%d", i+1, len(stages)))
		if err := s.run(ctx, counts); err != nil {
			return fmt.Errorf("stage %s: %w", s.name, err)
		}
		done("read", counts.Read, "written", counts.Written)
	}
	if err := imp.createIndexes(ctx, indexes); err != nil {
		return err
	}
	done := imp.progress.step("record batch counts")
	if err := imp.finish(ctx); err != nil {
		return err
	}
	done()
	return nil
}

// exec runs one set-based statement of a stage inside the import
// transaction and logs its duration and affected rows.
func (imp *Importer) exec(ctx context.Context, step, sql string, args ...any) error {
	done := imp.progress.step(step)
	tag, err := imp.tx.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", step, err)
	}
	done("rows", tag.RowsAffected())
	return nil
}

// copy runs one COPY into table from src, logging a heartbeat and its rate.
func (imp *Importer) copy(ctx context.Context, table string, columns []string, src pgx.CopyFromSource) (int64, error) {
	wrapped, done := imp.progress.copySource(table, src)
	n, err := imp.tx.CopyFrom(ctx, pgx.Identifier{table}, columns, wrapped)
	if err != nil {
		return n, fmt.Errorf("copy %s: %w", table, err)
	}
	done(n)
	return n, nil
}

// stages lists the stages of waves 1 and 2 in dependency order.
func (imp *Importer) stages() []stage {
	return []stage{
		{"org_units", imp.importOrgUnits},
		{"users", imp.importUsers},
		{"unit_memberships", imp.importUnitMemberships},
		{"groups", imp.importGroups},
		{"group_memberships", imp.importGroupMemberships},
		{"case_types", imp.importCaseTypes},
		{"cases", imp.importCases},
		{"grants", imp.importGrants},
		{"actors", imp.importActors},
		{"actor_contacts", imp.importActorContacts},
		{"actor_addresses", imp.importActorAddresses},
		{"case_actor_roles", imp.importCaseActorRoles},
		{"case_user_roles", imp.importCaseUserRoles},
		{"case_unit_roles", imp.importCaseUnitRoles},
		// wave 2
		{"thing_types", imp.importThingTypes},
		{"things", imp.importThings},
		{"thing_actor_roles", imp.roleStage(thingActorRoles)},
		{"case_things", imp.linkStage(caseThingLink)},
		{"parent_cases", imp.linkStage(parentCaseLink)},
		{"related_cases", imp.linkStage(relatedCaseLink)},
		{"document_types", imp.importDocumentTypes},
		{"documents", imp.importDocuments},
		{"document_grants", imp.importDocumentGrants},
		{"document_access_lists", imp.importDocumentAccessLists},
		{"case_documents", imp.linkStage(caseDocumentLink)},
		{"thing_documents", imp.linkStage(thingDocLink)},
		{"document_actor_roles", imp.roleStage(documentActorRoles)},
		{"timeline_entries", imp.importTimelineEntries},
		{"timeline_documents", imp.importTimelineDocuments},
		{"timeline_status", imp.importTimelineFinalStatus},
	}
}

// ensureEmptyTarget refuses a target holding an import batch or a case.
func ensureEmptyTarget(ctx context.Context, target *pgxpool.Pool) error {
	var used bool
	if err := target.QueryRow(ctx, targetUsedSQL).Scan(&used); err != nil {
		return fmt.Errorf("inspect the target: %w", err)
	}
	if used {
		return ErrTargetNotEmpty
	}
	return nil
}

// finish stores the counts on the import batch.
func (imp *Importer) finish(ctx context.Context) error {
	counts, err := json.Marshal(imp.report.Counts())
	if err != nil {
		return fmt.Errorf("encode counts: %w", err)
	}
	if _, err := imp.tx.Exec(ctx, finishBatchSQL, pgx.NamedArgs{"id": imp.batchID, "counts": counts}); err != nil {
		return fmt.Errorf("finish import batch: %w", err)
	}
	return nil
}

// loadRelationshipTypes reads the relationship types already in the target (seeds).
func (imp *Importer) loadRelationshipTypes(ctx context.Context) error {
	rows, err := imp.tx.Query(ctx, `SELECT code, id FROM relationship_type`)
	if err != nil {
		return fmt.Errorf("read relationship types: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var id uuid.UUID
		if err := rows.Scan(&code, &id); err != nil {
			return err
		}
		imp.relTypes[code] = id
	}
	return rows.Err()
}

// operator returns the user id of a legacy employee, or the import operator
// when the employee is unknown.
func (imp *Importer) operator(employeeID *int64) string {
	if employeeID != nil && imp.employees[*employeeID] {
		return strconv.FormatInt(*employeeID, 10)
	}
	return OperatorID
}

// known reports whether id was written as a subject of kind.
func (imp *Importer) known(id uuid.UUID, kind core.SubjectKind) bool {
	return imp.subjects[id] == kind
}

// copyRows copies rows into table.
func (imp *Importer) copyRows(ctx context.Context, table string, columns []string, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	_, err := imp.copy(ctx, table, columns, pgx.CopyFromRows(rows))
	return err
}

// copyFromSource streams the rows of query on the source into table; convert
// maps a source row to the target values, or nil to leave it out.
func (imp *Importer) copyFromSource(ctx context.Context, table string, columns []string, query string, convert func(pgx.Rows) ([]any, error)) (int, error) {
	rows, err := imp.source.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("read source for %s: %w", table, err)
	}
	defer rows.Close()
	n, err := imp.copy(ctx, table, columns, pgx.CopyFromFunc(func() ([]any, error) {
		for rows.Next() {
			values, err := convert(rows)
			if err != nil || values != nil {
				return values, err
			}
		}
		return nil, rows.Err()
	}))
	return int(n), err
}

// querySource runs query on the source and collects its rows into T (by column name).
func querySource[T any](ctx context.Context, imp *Importer, query string) ([]*T, error) {
	rows, err := imp.source.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read source: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[T])
	if err != nil {
		return nil, fmt.Errorf("scan source: %w", err)
	}
	return out, nil
}

// copyFromSourceMulti is copyFromSource where one source row may give several
// target rows (or none).
func (imp *Importer) copyFromSourceMulti(ctx context.Context, table string, columns []string, query string, convert func(pgx.Rows) ([][]any, error)) (int, error) {
	rows, err := imp.source.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("read source for %s: %w", table, err)
	}
	defer rows.Close()
	var pending [][]any
	n, err := imp.copy(ctx, table, columns, pgx.CopyFromFunc(func() ([]any, error) {
		for len(pending) == 0 {
			if !rows.Next() {
				return nil, rows.Err()
			}
			out, err := convert(rows)
			if err != nil {
				return nil, err
			}
			pending = out
		}
		next := pending[0]
		pending = pending[1:]
		return next, nil
	}))
	return int(n), err
}
