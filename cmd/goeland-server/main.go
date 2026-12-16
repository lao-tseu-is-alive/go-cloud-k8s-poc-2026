// Command goeland-server runs the Goéland POC as a single binary; this file
// only reads the command line and hands it to internal/app (GLD-115), with the
// built SPA embedded here (an embed cannot reach a parent directory).
//
// Usage:
//
//	goeland-server            run the server (configured by environment variables)
//	goeland-server migrate    apply the migrations as the schema owner, grant the
//	                          runtime role GOELAND_DB_APP_ROLE, and exit (GLD-046)
//	goeland-server demo-seed [-profile small|demo] [-lang fr|en|de]
//	                          generate the synthetic demo data in a brand-new
//	                          database through the API, and exit (GLD-079)
//	goeland-server notify [-watch]
//	                          mail the notifications the servers leave to it
//	                          (GOELAND_NOTIFY_SENDER=worker, GLD-112): one pass and
//	                          exit, or -watch with probes and metrics
//	goeland-server --version  print "<app> v<Version> (revision <rev>, built <stamp>)" and exit
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/app"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// frontendFiles is the built SPA (make front-build). The all: prefix keeps
// the files whose names start with "_" or ".", such as Vite's chunks.
//
//go:embed all:goeland-front/dist
var frontendFiles embed.FS

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(versionLine())
		return
	}
	os.Exit(run(flag.Args()))
}

// run dispatches the command line to its command and returns the exit code.
func run(args []string) int {
	switch {
	case len(args) == 0:
		frontend, err := fs.Sub(frontendFiles, "goeland-front/dist")
		if err != nil {
			fmt.Fprintln(os.Stderr, "goeland-server: embedded frontend:", err)
			return 1
		}
		return app.Serve(frontend)
	case len(args) == 1 && args[0] == "migrate":
		return app.Migrate()
	case args[0] == "demo-seed":
		return app.DemoSeed(args[1:])
	case args[0] == "notify":
		return app.Notify(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "goeland-server: unknown command %q (usage: goeland-server [migrate | demo-seed | notify] [--version])\n", strings.Join(args, " "))
		return 2
	}
}

// versionLine renders the build identity checked by make release-check.
func versionLine() string {
	return fmt.Sprintf("%s v%s (revision %s, built %s)", version.AppNameKebab, version.Version, version.Revision, version.BuildStamp)
}
