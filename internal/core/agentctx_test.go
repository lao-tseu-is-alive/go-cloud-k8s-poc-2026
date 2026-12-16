package core

import (
	"context"
	"testing"
)

func TestAgentOriginMarksAuditMetadataWithoutChangingIt(t *testing.T) {
	ctx := context.Background()
	if AgentOrigin(ctx) != "" || AgentOrigin(WithAgentOrigin(ctx, "")) != "" {
		t.Fatal("a person's context carries no agent")
	}
	if got := withAgentMetadata(ctx, nil); got == nil || len(got) != 0 {
		t.Fatalf("a person's change keeps empty metadata, got %v", got)
	}
	agent := WithAgentOrigin(ctx, AgentChannelMCP)
	original := map[string]any{"cause": "X"}
	got := withAgentMetadata(agent, original)
	if got["via"] != AgentChannelMCP || got["cause"] != "X" {
		t.Fatalf("an agent's change says via MCP and keeps the rest, got %v", got)
	}
	if _, changed := original["via"]; changed {
		t.Fatal("the caller's metadata must not be modified")
	}
}
