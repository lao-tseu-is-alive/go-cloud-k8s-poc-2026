package agentctx

import (
	"context"
	"testing"
)

func TestAgentOriginMarksAuditMetadataWithoutChangingIt(t *testing.T) {
	ctx := context.Background()
	if Origin(ctx) != "" || Origin(WithOrigin(ctx, "")) != "" {
		t.Fatal("a person's context carries no agent")
	}
	if got := WithMetadata(ctx, nil); got == nil || len(got) != 0 {
		t.Fatalf("a person's change keeps empty metadata, got %v", got)
	}
	agent := WithOrigin(ctx, ChannelMCP)
	original := map[string]any{"cause": "X"}
	got := WithMetadata(agent, original)
	if got["via"] != ChannelMCP || got["cause"] != "X" {
		t.Fatalf("an agent's change says via MCP and keeps the rest, got %v", got)
	}
	if _, changed := original["via"]; changed {
		t.Fatal("the caller's metadata must not be modified")
	}
}
