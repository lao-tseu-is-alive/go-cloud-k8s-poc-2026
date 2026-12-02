package core

import (
	"context"
	"maps"
)

// AgentChannelMCP names the Model Context Protocol endpoint of the demo
// (GLD-097) as the channel an agent acted through.
const AgentChannelMCP = "MCP"

// agentCtxKey carries the channel through which an agent, not a person
// typing in the SPA, makes a request. Only in-process code sets it: the /mcp
// endpoint puts it on the requests it serves itself, so no HTTP client can
// claim or strip it.
type agentCtxKey struct{}

// WithAgentOrigin returns a context marking its requests as made by an agent
// through channel (AgentChannelMCP). An empty channel leaves ctx unchanged.
func WithAgentOrigin(ctx context.Context, channel string) context.Context {
	if channel == "" {
		return ctx
	}
	return context.WithValue(ctx, agentCtxKey{}, channel)
}

// AgentOrigin returns the channel of the agent behind ctx, or "" for a person.
func AgentOrigin(ctx context.Context) string {
	if channel, ok := ctx.Value(agentCtxKey{}).(string); ok {
		return channel
	}
	return ""
}

// withAgentMetadata returns the metadata of an audit event, adding the agent
// channel under "via" when ctx carries one; metadata itself is not modified.
func withAgentMetadata(ctx context.Context, metadata map[string]any) map[string]any {
	channel := AgentOrigin(ctx)
	if channel == "" {
		if metadata == nil {
			return map[string]any{}
		}
		return metadata
	}
	out := make(map[string]any, len(metadata)+1)
	maps.Copy(out, metadata)
	out["via"] = channel
	return out
}
