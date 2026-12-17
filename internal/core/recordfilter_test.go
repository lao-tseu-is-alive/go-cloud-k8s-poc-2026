package core

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestRecordFilterAddTo(t *testing.T) {
	f, err := ParseRecordFilter("", "2026-10-27", "u-1")
	if err != nil {
		t.Fatal(err)
	}
	args := f.AddTo(pgx.NamedArgs{})
	if args["created_by"] != "u-1" || args["created_from"] != nil || args["created_to"] != "2026-10-27" {
		t.Fatalf("args = %v", args)
	}
}
