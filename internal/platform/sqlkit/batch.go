package sqlkit

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// Batch loading for list pages: one query per kind of related row for a whole
// page instead of one per row. Every query takes its ids as the @ids uuid[]
// argument (`WHERE col = ANY(@ids::uuid[])`).

// UniqueIDs returns ids without duplicates, in first-seen order.
func UniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// collectByIDs runs sql with @ids and scans every row as T by name. No ids runs
// no query.
func collectByIDs[T any](ctx context.Context, q Querier, sql string, ids []uuid.UUID) ([]*T, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, sql, pgx.NamedArgs{"ids": UniqueIDs(ids)})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[T])
}

// CollectIndexedTx loads the rows of sql for ids and indexes them by key; every
// id must match a row, otherwise it returns apperr.ErrNotFound (a list page never shows
// a row whose parent reference is missing).
func CollectIndexedTx[T any](ctx context.Context, q Querier, sql string, ids []uuid.UUID, key func(*T) uuid.UUID) (map[uuid.UUID]*T, error) {
	rows, err := collectByIDs[T](ctx, q, sql, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*T, len(rows))
	for _, row := range rows {
		byID[key(row)] = row
	}
	for _, id := range ids {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("%w: %s", apperr.ErrNotFound, id)
		}
	}
	return byID, nil
}

// CollectGroupedTx loads the rows of sql for ids and groups them by key, in the
// query's order; an id without rows maps to nothing.
func CollectGroupedTx[T any](ctx context.Context, q Querier, sql string, ids []uuid.UUID, key func(*T) uuid.UUID) (map[uuid.UUID][]*T, error) {
	rows, err := collectByIDs[T](ctx, q, sql, ids)
	if err != nil {
		return nil, err
	}
	grouped := make(map[uuid.UUID][]*T, len(ids))
	for _, row := range rows {
		k := key(row)
		grouped[k] = append(grouped[k], row)
	}
	return grouped, nil
}

// IDsOf maps items to their ids, for the batch loaders.
func IDsOf[T any](items []T, id func(T) uuid.UUID) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, id(item))
	}
	return slices.Clip(ids)
}
