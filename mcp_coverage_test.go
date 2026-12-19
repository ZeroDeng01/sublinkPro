package main

import (
	"strings"
	"testing"

	"sublink/routers"
	"sublink/services/mcp"

	"github.com/gin-gonic/gin"
)

func TestMCPRouteCoverage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routers.RegisterApplication(r, "test", nil)
	coverage, err := mcp.Coverage()
	if err != nil {
		t.Fatal(err)
	}

	registered := make(map[string]mcp.CoverageEntry)
	for _, entry := range coverage {
		key := entry.Method + " " + entry.Path
		if _, ok := registered[key]; ok {
			t.Errorf("duplicate coverage entry: %s", key)
		}
		registered[key] = entry
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		handler := strings.TrimPrefix(route.Handler, "sublink/api.")
		entry, ok := registered[key]
		if !ok {
			t.Errorf("unclassified route: %s %s", key, handler)
			continue
		}
		delete(registered, key)
		if entry.Operation != handler {
			t.Errorf("coverage operation mismatch for %s: %q, want %q", key, entry.Operation, handler)
		}
	}
	for key := range registered {
		t.Errorf("coverage entry has no registered route: %s", key)
	}
}
