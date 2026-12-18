package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"sublink/models"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

func TestCheckDialerDoesNotOverrideSubscriptionRules(t *testing.T) {
	setupClientsAPITestDB(t)
	config, err := json.Marshal(map[string]string{"clash": writeTestClashTemplate(t)})
	if err != nil {
		t.Fatal(err)
	}
	front := models.Node{Name: "test-front", LinkName: "test-front", Link: "socks5://front.example:1080#test-front"}
	if err := front.Add(); err != nil {
		t.Fatal(err)
	}
	for i, test := range []struct {
		name, mode           string
		rule                 bool
		wantDialer, wantFrom string
	}{
		{"shared fallback", models.NodeDialerShared, false, "test-front", "node"},
		{"shared with rule", models.NodeDialerShared, true, "test", "rule"},
		{"test only", models.NodeDialerTestOnly, false, "", "none"},
		{"test only with rule", models.NodeDialerTestOnly, true, "test", "rule"},
	} {
		t.Run(test.name, func(t *testing.T) {
			name := fmt.Sprintf("target-%d", i)
			target := models.Node{Name: name, LinkName: name, Link: fmt.Sprintf("socks5://%s.example:1080#%s", name, name)}
			if err := (models.NodeDialerUpdate{Mode: &test.mode, NodeID: &front.ID}).Apply(&target); err != nil {
				t.Fatal(err)
			}
			if err := target.Add(); err != nil {
				t.Fatal(err)
			}
			sub := models.Subcription{Name: name, Config: string(config), Nodes: []models.Node{front, target}}
			if err := sub.Add(); err != nil {
				t.Fatal(err)
			}
			if err := sub.AddNode(); err != nil {
				t.Fatal(err)
			}
			broken := models.SubscriptionChainRule{
				SubscriptionID: sub.ID, Name: "missing front", Enabled: true,
				ChainConfig:  `[{"type":"specified_node","nodeId":999}]`,
				TargetConfig: fmt.Sprintf(`{"type":"specified_node","nodeId":%d}`, target.ID),
			}
			if err := broken.Add(); err != nil {
				t.Fatal(err)
			}
			if test.rule {
				rule := models.SubscriptionChainRule{
					SubscriptionID: sub.ID, Name: "export rule", Enabled: true, Sort: 1,
					ChainConfig: `[{"type":"template_group","groupName":"test"}]`, TargetConfig: broken.TargetConfig,
				}
				if err := rule.Add(); err != nil {
					t.Fatal(err)
				}
			}

			prepared, ok := buildPreparedResponseFromSubscription(sub, "clash", 0)
			if !ok {
				t.Fatal("prepare Clash subscription")
			}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/c?client=clash", nil)
			bridge, _, ok := buildPreparedMihomoYAML(ctx, prepared)
			if !ok {
				t.Fatalf("build YAML: %s", recorder.Body.String())
			}
			var output struct{ Proxies []map[string]any }
			if err := yaml.Unmarshal(bridge.Body, &output); err != nil {
				t.Fatal(err)
			}
			names := make(map[string]map[string]any)
			for _, proxy := range output.Proxies {
				if proxyName, ok := proxy["name"].(string); ok {
					names[proxyName] = proxy
				}
			}
			if names[front.Name] == nil || names[target.Name] == nil {
				t.Fatalf("front and target must remain available in the subscription: %s", bridge.Body)
			}
			if got, present := names[target.Name]["dialer-proxy"]; present != (test.wantDialer != "") || (present && got != test.wantDialer) {
				t.Fatalf("target dialer = %v (present %v), want %q", got, present, test.wantDialer)
			}

			preview := httptest.NewRecorder()
			ctx, _ = gin.CreateTestContext(preview)
			ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(sub.ID)}}
			ctx.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/preview?view=export-dialers", nil)
			PreviewChainLinks(ctx)
			var previewBody struct {
				Data struct{ MatchSummary []ExportDialerMatch }
			}
			if err := json.Unmarshal(preview.Body.Bytes(), &previewBody); err != nil {
				t.Fatal(err)
			}
			for _, row := range previewBody.Data.MatchSummary {
				if row.NodeID == target.ID && row.ExportDialer == test.wantDialer && row.ExportSource == test.wantFrom && row.MatchedRule != broken.Name {
					return
				}
			}
			t.Fatalf("preview mismatch: %s", preview.Body.String())
		})
	}
}

func TestLegacyClashDialerNormalizesRuleAlias(t *testing.T) {
	nodes := []models.Node{{ID: 1, Name: "gateway"}, {ID: 2, Name: "target"}}
	rules := []models.SubscriptionChainRule{{
		ID: 1, Enabled: true,
		ChainConfig:  `[{"type":"template_group","groupName":"gateway"}]`,
		TargetConfig: `{"type":"specified_node","nodeId":2}`,
	}}
	plan := buildClashDialerPlan(nodes, rules, map[int]string{1: "renamed-gateway"})
	if got := plan.resolve(nodes[1], "target"); got.name != "renamed-gateway" || got.rule == nil {
		t.Fatalf("legacy export dialer = %#v, want the normalized rule reference", got)
	}
}

func TestChainPreviewKeepsLegacyScriptContext(t *testing.T) {
	setupClientsAPITestDB(t)
	node := models.Node{Name: "original", LinkName: "original", Link: "socks5://target.example:1080#original"}
	if err := node.Add(); err != nil {
		t.Fatal(err)
	}
	sub := models.Subcription{Name: "legacy-preview", Nodes: []models.Node{node}}
	if err := sub.Add(); err != nil {
		t.Fatal(err)
	}
	if err := sub.AddNode(); err != nil {
		t.Fatal(err)
	}
	script := models.Script{Name: "preview client context", Content: `function filterNode(nodes, clientType) {
		nodes[0].Name = clientType;
		return nodes;
	}`}
	if err := script.Add(); err != nil {
		t.Fatal(err)
	}
	if err := sub.AddScripts([]int{script.ID}); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ query, name string }{
		{"", "none"}, {"?view=export-dialers", "clash"},
	} {
		preview := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(preview)
		ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(sub.ID)}}
		ctx.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/preview"+test.query, nil)
		PreviewChainLinks(ctx)
		var body struct {
			Data struct{ MatchSummary []map[string]any }
		}
		if err := json.Unmarshal(preview.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		rows := body.Data.MatchSummary
		if len(rows) != 1 || rows[0]["nodeName"] != test.name {
			t.Fatalf("preview %q must keep script context %q: %s", test.query, test.name, preview.Body.String())
		}
		if _, hasExport := rows[0]["exportSource"]; hasExport != (test.query != "") {
			t.Fatalf("export fields must be opt-in: %s", preview.Body.String())
		}
	}
}
