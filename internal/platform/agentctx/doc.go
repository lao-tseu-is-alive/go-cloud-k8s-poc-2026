// Package agentctx carries the agent behind a request (GLD-097, GLD-117): the
// channel it acted through (the MCP endpoint of the demo) and the client it
// announced, set by the MCP server and read by the audit (WithMetadata) and the
// AI proposals. It knows no domain.
package agentctx
