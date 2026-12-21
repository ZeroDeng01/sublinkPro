package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sublink/models"
	"sublink/node/protocol"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

func TestClashRejectsSavedSelfReferenceAtExport(t *testing.T) {
	setupClientsAPITestDB(t)
	sub, target := createClientSubscriptionFixture(t, writeTestClashTemplate(t), "", "chain-export", "chain-export-token", "target")
	payload, err := json.Marshal(models.SubscriptionChainRule{
		Name:         "test rule",
		Enabled:      true,
		ChainConfig:  fmt.Sprintf(`[{"type":"specified_node","nodeId":%d}]`, target.ID),
		TargetConfig: fmt.Sprintf(`{"type":"specified_node","nodeId":%d}`, target.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	saved := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(saved)
	ctx.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", bytes.NewReader(payload))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(sub.ID)}}
	CreateChainRule(ctx)
	if saved.Code != http.StatusOK || len(models.GetChainRulesBySubscriptionID(sub.ID)) != 1 {
		t.Fatalf("rule was not saved: %d %s", saved.Code, saved.Body.String())
	}

	rec := performClientRequest(t, http.MethodGet, "/c/?token=chain-export-token&client=clash")
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "target → target") {
		t.Fatalf("cyclic configuration was served: %d %s", rec.Code, rec.Body.String())
	}
}

func TestClashDialerReferenceSurvivesNodeRenameAndFailsAfterDeletion(t *testing.T) {
	setupClientsAPITestDB(t)
	sub, target := createClientSubscriptionFixture(t, writeTestClashTemplate(t), "", "rename-chain", "rename-chain-token", "target")
	upstream := models.Node{Name: "upstream", LinkName: "upstream", Link: "socks5://upstream.example:1080#upstream"}
	if err := upstream.Add(); err != nil {
		t.Fatal(err)
	}
	sub.Nodes = []models.Node{upstream}
	if err := sub.AddNode(); err != nil {
		t.Fatal(err)
	}
	mode := models.NodeDialerShared
	if err := models.BatchUpdateDialerProxy([]int{target.ID}, models.NodeDialerUpdate{Mode: &mode, NodeID: &upstream.ID}); err != nil {
		t.Fatal(err)
	}
	upstream.NameMode = models.NodeNameModeRemark
	upstream.Name = "renamed"
	if err := upstream.Update(false); err != nil {
		t.Fatal(err)
	}
	path := "/c/?token=rename-chain-token&client=mihomo"
	rec := performClientRequest(t, http.MethodGet, path)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "dialer-proxy: renamed") {
		t.Fatalf("renamed reference failed: %d %s", rec.Code, rec.Body.String())
	}

	if err := upstream.Del(); err != nil {
		t.Fatal(err)
	}
	rec = performClientRequest(t, http.MethodGet, path)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "代理依赖不存在") {
		t.Fatalf("deleted reference yielded a broken config: %d %s", rec.Code, rec.Body.String())
	}
}

func TestStashChecksBothBridgeAndConvertedDependencies(t *testing.T) {
	setupClientsAPITestDB(t)
	sub, target := createClientSubscriptionFixture(t, writeTestClashTemplate(t), "", "stash-chain", "stash-chain-token", "target")
	upstream := models.Node{Name: "upstream", LinkName: "upstream", Link: "socks5://upstream.example:1080#upstream"}
	if err := upstream.Add(); err != nil {
		t.Fatal(err)
	}
	sub.Nodes = []models.Node{upstream}
	if err := sub.AddNode(); err != nil {
		t.Fatal(err)
	}
	group := "test"
	if err := models.BatchUpdateDialerProxy([]int{target.ID}, models.NodeDialerUpdate{Name: &group}); err != nil {
		t.Fatal(err)
	}
	for _, cyclic := range []bool{false, true} {
		func() {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct{ Data, Client string }
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if err := protocol.CheckClashDependencies([]byte(request.Data)); err != nil || request.Client != "Stash" ||
					!strings.Contains(request.Data, "dialer-proxy: test") {
					t.Errorf("invalid Stash conversion input: %s (%v)", request.Data, err)
				}
				if cyclic {
					request.Data = "proxies: [{name: target, dialer-proxy: G}]\nproxy-groups: [{name: G, proxies: [target]}]"
				} else {
					var config struct{ Proxies []map[string]any }
					if err := yaml.Unmarshal([]byte(request.Data), &config); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					converted, err := yaml.Marshal(config)
					if err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					request.Data = string(converted)
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(gin.H{"status": "success", "data": gin.H{"par_res": request.Data}}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			saveSubStoreSettings(t, server.URL, []string{"stash"})
			rec := performClientRequest(t, http.MethodGet, "/c/?token=stash-chain-token&client=stash")
			if !cyclic {
				if rec.Code != http.StatusOK || protocol.CheckClashDependencies(rec.Body.Bytes()) != nil ||
					!strings.Contains(rec.Body.String(), "dialer-proxy: test") || !strings.Contains(rec.Body.String(), "proxy-groups:") {
					t.Fatalf("invalid Stash YAML: %d %s", rec.Code, rec.Body.String())
				}
			} else if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "target → G → target") {
				t.Fatalf("cyclic converted output was served: %d %s", rec.Code, rec.Body.String())
			}
		}()
	}
}

func TestClashRejectsCycleIntroducedBySubMod(t *testing.T) {
	setupClientsAPITestDB(t)
	sub, _ := createClientSubscriptionFixture(t, writeTestClashTemplate(t), "", "script-cycle", "script-cycle-token", "target")
	script := models.Script{
		Name: "cycle introduced after rendering",
		Content: `function subMod(text) {
  return text.replace('name: target', 'name: target\n    dialer-proxy: test');
}`,
	}
	if err := script.Add(); err != nil {
		t.Fatal(err)
	}
	if err := sub.AddScripts([]int{script.ID}); err != nil {
		t.Fatal(err)
	}
	rec := performClientRequest(t, http.MethodGet, "/c/?token=script-cycle-token&client=clash")
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "target → test → target") {
		t.Fatalf("script cycle was not rejected: %d %s", rec.Code, rec.Body.String())
	}
}
