package mcp

import (
	"strings"
	"testing"
)

func TestMCPCoverageTools(t *testing.T) {
	server := New("test")
	coverage, err := Coverage()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range coverage {
		if entry.Operation == "" || entry.Owner == "" {
			t.Errorf("missing coverage fields: %s %s", entry.Method, entry.Path)
		}
		switch entry.Status {
		case "tool", "partial":
			declared, ok := server.tools[entry.Target]
			scope := declared.scope.module + ":" + declared.scope.access
			for _, extra := range declared.required {
				scope += "+" + extra.module + ":" + extra.access
			}
			if !ok || entry.Scope != scope || entry.Test == "" {
				t.Errorf("missing tool, scope or test: %+v", entry)
			}
		case "web":
			if entry.Target == "" || !strings.HasPrefix(entry.Target, "/") || entry.Scope == "" || entry.Test == "" {
				t.Errorf("missing Web handoff: %+v", entry)
			}
		case "pending", "protocol", "public", "internal", "compatibility":
			if entry.Target == "" {
				t.Errorf("missing coverage disposition: %+v", entry)
			}
		default:
			t.Errorf("invalid coverage status: %+v", entry)
		}
	}
}
