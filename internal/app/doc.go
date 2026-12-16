// Package app is the Goéland server application behind cmd/goeland-server
// (GLD-115): the configuration read from the environment, the wiring of every
// module onto one shared Vanguard transcoder (REST under /api/ plus Connect,
// gRPC and gRPC-Web), the HTTP and metrics listeners with their graceful
// shutdown, and the commands of the binary, one exported entry point each:
//
//	Serve      run the server, the built SPA passed in by the command
//	Migrate    apply the migrations as the schema owner and grant the runtime
//	           role GOELAND_DB_APP_ROLE (GLD-046)
//	DemoSeed   generate the synthetic demo in a brand-new database through the
//	           in-process API (GLD-079)
//	Notify     mail the notifications the servers leave to the sender
//	           (GOELAND_NOTIFY_SENDER=worker, GLD-112), once or with -watch
//
// Each returns the process exit code. The end-to-end tests of the API
// (scenario, API surface, authorization matrix, demo, MCP) live here, next to
// the wiring they drive.
package app
