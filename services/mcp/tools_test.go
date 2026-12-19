package mcp

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPToolCallLimitKeepsDiscoveryAvailable(t *testing.T) {
	server := New("test")
	state := requestState{identity: identity{id: "fixture", permissions: Permissions{"profile": "read"}}, toolBudget: rateBudget{Burst: 1}}
	ctx := context.WithValue(t.Context(), requestStateKey{}, state)
	invocations := 0
	handle := server.authorizeTools(func(_ context.Context, _ string, _ sdk.Request) (sdk.Result, error) {
		invocations++
		return &sdk.CallToolResult{}, nil
	})
	call := &sdk.CallToolRequest{Params: &sdk.CallToolParamsRaw{Name: "profile_get"}}
	if _, err := handle(ctx, "tools/call", call); err != nil {
		t.Fatal(err)
	}
	result, err := handle(ctx, "tools/call", call)
	denied, ok := result.(*sdk.CallToolResult)
	if err != nil || !ok || !denied.IsError || invocations != 1 {
		t.Fatalf("expected a tool rate limit with one invocation, got %v, %v, %d", result, err, invocations)
	}
	if problem, ok := denied.StructuredContent.(failure); !ok || problem.Code != "RATE_LIMITED" {
		t.Fatalf("unexpected tool error: %v", denied.StructuredContent)
	}
	result, err = handle(ctx, "tools/list", &sdk.ListToolsRequest{})
	list, ok := result.(*sdk.ListToolsResult)
	if err != nil || !ok || len(list.Tools) == 0 {
		t.Fatalf("tool discovery unavailable after tool rate limit: %v, %v", result, err)
	}
}
