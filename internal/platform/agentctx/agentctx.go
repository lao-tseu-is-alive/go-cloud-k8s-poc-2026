package agentctx

import (
	"context"
	"maps"
)

// ChannelMCP names the Model Context Protocol endpoint of the demo
// (GLD-097) as the channel an agent acted through.
const ChannelMCP = "MCP"

// agentCtxKey carries the agent behind a request (agentInfo), not a person
// typing in the SPA. Only in-process code sets it: the /mcp endpoint puts it on
// the requests it serves itself, so no HTTP client can claim or strip it.
type agentCtxKey struct{}

// agentInfo is the channel an agent acted through and, when known, the client
// it connected with (e.g. "claude-ai" 0.1.0), as that client announced itself.
type agentInfo struct {
	channel, client, clientVersion string
}

// WithOrigin returns a context marking its requests as made by an agent
// through channel (ChannelMCP). An empty channel leaves ctx unchanged.
func WithOrigin(ctx context.Context, channel string) context.Context {
	if channel == "" {
		return ctx
	}
	info := agentInfoOf(ctx)
	info.channel = channel
	return context.WithValue(ctx, agentCtxKey{}, info)
}

// WithClient adds to an agent's context the client it connected with, as
// that client named itself (unverified; GLD-030 records it with a proposal).
// It does nothing on a context without an agent origin.
func WithClient(ctx context.Context, client, version string) context.Context {
	info := agentInfoOf(ctx)
	if info.channel == "" {
		return ctx
	}
	info.client, info.clientVersion = client, version
	return context.WithValue(ctx, agentCtxKey{}, info)
}

// agentInfoOf returns the agent behind ctx, zero for a person.
func agentInfoOf(ctx context.Context) agentInfo {
	info, _ := ctx.Value(agentCtxKey{}).(agentInfo)
	return info
}

// Origin returns the channel of the agent behind ctx, or "" for a person.
func Origin(ctx context.Context) string {
	return agentInfoOf(ctx).channel
}

// Client returns the client an agent connected with and its version, as
// announced by that client, or "" for a person or an unknown client.
func Client(ctx context.Context) (client, version string) {
	info := agentInfoOf(ctx)
	return info.client, info.clientVersion
}

// WithMetadata returns the metadata of an audit event, adding the agent
// channel under "via" when ctx carries one; metadata itself is not modified.
func WithMetadata(ctx context.Context, metadata map[string]any) map[string]any {
	channel := Origin(ctx)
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
