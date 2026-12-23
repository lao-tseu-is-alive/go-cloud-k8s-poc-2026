package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// modulePath prefixes every import of the repository's own packages.
const modulePath = "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/"

// rank orders the packages: a package may import only packages of a lower
// rank, never of the same or a higher one, except inside one domain (a
// domain's module/ imports its domain) and inside a layer marked shared.
type rank struct {
	// layer names the layer in failure messages.
	layer string
	// order is the position: lower imports nothing above it.
	order int
	// shared lets the packages of this rank import each other.
	shared bool
}

// Layers, lowest first. The foundation (internal/platform: settings readers,
// database startup, probes and metrics, the sentinel errors, the SQL and RPC
// kits, the outbox delivery, the agent context; the auth adapter, the blob
// stores, the version) knows no domain and not core; core is the subject
// kernel every domain builds on, resting on the evaluation of rights
// (internal/rights, a rank of its own below core: core imports it, it imports
// no core type, GLD-117); the guards (rank 0) are the rules a domain
// owns but lower domains must apply (the case guard of casefile, the trace of
// the AI proposals), so no rule of a domain stays in core to break an import
// cycle (GLD-117); the domains follow the import order of
// AGENTS.md (casefile → proposal → circulation → task → timeline → core,
// casefile → retention → core, portal → casefile), a domain importing only
// domains of a lower rank; the adapters assemble domains (the MCP server of
// the demo above the demo data it serves); the application (internal/app)
// wires them all into the server; cmd is imported by nothing, and the server
// command holds no more than its command line (thinCommands).
var (
	foundation  = rank{layer: "foundation", order: 0, shared: true}
	rights      = rank{layer: "rights", order: 1}
	kernel      = rank{layer: "core", order: 2}
	guards      = rank{layer: "guard (rank 0)", order: 10}
	domain1     = rank{layer: "domain (rank 1)", order: 11}
	domain2     = rank{layer: "domain (rank 2)", order: 12}
	domain3     = rank{layer: "domain (rank 3)", order: 13}
	domain4     = rank{layer: "domain (rank 4)", order: 14}
	domain5     = rank{layer: "domain (rank 5)", order: 15}
	domain6     = rank{layer: "domain (rank 6)", order: 16}
	adapter     = rank{layer: "adapter", order: 20}
	adapter2    = rank{layer: "adapter (rank 2)", order: 21}
	application = rank{layer: "application", order: 25}
	command     = rank{layer: "cmd", order: 30}
)

// layers classifies every package by its path (a directory and everything
// below it), the most specific prefix winning. A new package must be added
// here, in the layer its imports allow.
var layers = map[string]rank{
	"internal/archtest":    foundation,
	"internal/authadapter": foundation,
	"internal/blobstore":   foundation,
	"internal/platform":    foundation,
	"internal/version":     foundation,

	"internal/core":   kernel,
	"internal/rights": rights,

	"internal/aiaction":       guards,
	"internal/casefile/guard": guards,

	"internal/access":    domain1,
	"internal/actor":     domain1,
	"internal/document":  domain1,
	"internal/orgunit":   domain1,
	"internal/retention": domain1,
	"internal/thing":     domain1,
	"internal/timeline":  domain1,

	"internal/notification": domain2,
	"internal/task":         domain2,

	"internal/circulation": domain3,

	"internal/proposal": domain4,

	"internal/casefile": domain5,

	"internal/caseexport":     domain6,
	"internal/lettertemplate": domain6,
	"internal/portal":         domain6,

	"internal/demodata":     adapter,
	"internal/integration":  adapter,
	"internal/legacyimport": adapter,

	"internal/mcpserver": adapter2,

	"internal/app": application,

	"cmd": command,
}

// TestImportLayers fails when a production file (tests excluded) imports a
// package of a higher rank, or of the same rank outside a shared layer and the
// importer's own domain, or when a package is not classified.
func TestImportLayers(t *testing.T) {
	root := filepath.Join("..", "..")
	imports := productionImports(t, root)
	for _, known := range []string{"internal/core", "internal/casefile/module", "cmd/goeland-server"} {
		if _, ok := imports[known]; !ok {
			t.Fatalf("%s not found: the walk did not see the repository", known)
		}
	}
	packages := make([]string, 0, len(imports))
	for pkg := range imports {
		packages = append(packages, pkg)
	}
	sort.Strings(packages)
	for _, pkg := range packages {
		from, fromKey, ok := classify(pkg)
		if !ok {
			t.Errorf("%s is in no layer: classify it in internal/archtest/layers_test.go", pkg)
			continue
		}
		for _, imported := range imports[pkg] {
			if reason := refused(from, fromKey, imported); reason != "" {
				t.Errorf("%s (%s) must not import %s: %s", pkg, from.layer, imported, reason)
			}
		}
	}
}

// thinCommands lists, for a command reduced to its command line (GLD-115),
// the only repository packages it may import: everything else belongs to the
// application.
var thinCommands = map[string][]string{
	"cmd/goeland-server": {"internal/app", "internal/version"},
}

// TestThinCommands fails when a thin command imports more than its list.
func TestThinCommands(t *testing.T) {
	imports := productionImports(t, filepath.Join("..", ".."))
	for command, allowed := range thinCommands {
		got, ok := imports[command]
		if !ok {
			t.Fatalf("%s not found", command)
		}
		for _, imported := range got {
			if !slices.Contains(allowed, imported) {
				t.Errorf("%s imports %s: a thin command imports only %v, the rest goes to internal/app", command, imported, allowed)
			}
		}
	}
}

// refused explains why a package of rank from (classified by fromKey) may not
// import imported, or returns "" when it may.
func refused(from rank, fromKey, imported string) string {
	if imported == "cmd" || strings.HasPrefix(imported, "cmd/") {
		return "nothing imports a command"
	}
	to, toKey, ok := classify(imported)
	switch {
	case !ok:
		return "the imported package is in no layer"
	case toKey == fromKey, to.order < from.order:
		return ""
	case to.order == from.order && from.shared:
		return ""
	default:
		return "it is in layer " + to.layer + ", not below"
	}
}

// classify returns the rank of a package and the prefix that classified it.
func classify(pkg string) (rank, string, bool) {
	best := ""
	for prefix := range layers {
		if (pkg == prefix || strings.HasPrefix(pkg, prefix+"/")) && len(prefix) > len(best) {
			best = prefix
		}
	}
	r, ok := layers[best]
	return r, best, ok
}

// productionImports maps each package directory under internal/ and cmd/ to
// the repository packages its non-test files import (generated code aside).
func productionImports(t *testing.T, root string) map[string][]string {
	t.Helper()
	result := map[string][]string{}
	fset := token.NewFileSet()
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				return err
			}
			pkg := filepath.ToSlash(rel)
			if _, seen := result[pkg]; !seen {
				result[pkg] = nil
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if own, found := strings.CutPrefix(imported, modulePath); found && !strings.HasPrefix(own, "gen/") {
					result[pkg] = append(result[pkg], own)
				}
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return result
}

// TestLayerRules pins the rules on examples, so that a change of the table
// that loosens them shows here.
func TestLayerRules(t *testing.T) {
	cases := []struct {
		from, imported string
		allowed        bool
	}{
		{"internal/casefile", "internal/timeline", true},
		{"internal/casefile/module", "internal/casefile", true},
		{"internal/portal/module", "internal/notification", true},
		{"internal/core/coretest", "internal/core/module", true},
		{"internal/blobstore/s3store", "internal/blobstore", true},
		{"internal/timeline", "internal/casefile", false},
		{"internal/task", "internal/notification", false},
		{"internal/core", "internal/timeline", false},
		{"internal/authadapter", "internal/core", false},
		{"internal/casefile", "internal/demodata", false},
		{"internal/platform/dbrun", "internal/platform/envconf", true},
		{"internal/platform/dbrun", "internal/core/module", false},
		{"internal/platform/envconf", "internal/notification", false},
		{"internal/demodata", "internal/legacyimport", false},
		{"internal/demodata", "cmd/goeland-server", false},
		{"internal/mcpserver", "internal/demodata", true},
		{"internal/app", "internal/mcpserver", true},
		{"internal/mcpserver", "internal/app", false},
		{"internal/demodata", "internal/app", false},
		{"internal/demodata", "internal/mcpserver", false},
		{"internal/core", "internal/unknown", false},
		{"internal/core", "internal/rights", true},
		{"internal/rights", "internal/core", false},
		{"internal/rights", "internal/platform/sqlkit", true},
		{"internal/casefile/guard", "internal/core", true},
		{"internal/aiaction", "internal/casefile/guard", false},
		{"internal/casefile/guard", "internal/casefile", false},
		{"internal/proposal", "internal/aiaction", true},
	}
	for _, tc := range cases {
		from, fromKey, ok := classify(tc.from)
		if !ok {
			t.Fatalf("%s is in no layer", tc.from)
		}
		if got := refused(from, fromKey, tc.imported) == ""; got != tc.allowed {
			t.Errorf("%s importing %s: allowed=%v, want %v", tc.from, tc.imported, got, tc.allowed)
		}
	}
}
