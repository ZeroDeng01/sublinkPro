package routers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sublink/database"
	"sublink/models"
	"testing"
)

func TestSubscriptionAccessLogsAreReadOnDemand(t *testing.T) {
	router, _, token := setupMCP(t)
	subscription := models.Subcription{Name: "access-log-test"}
	if err := subscription.Add(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := subscription.Del(); err != nil {
			t.Error(err)
		}
	})
	const loggedIP = "192.0.2.9"
	const otherIP = "192.0.2.10"
	Share(router)
	for _, log := range []models.SubLogs{
		{SubcriptionID: subscription.ID, ShareID: 11, IP: loggedIP, Count: 4},
		{SubcriptionID: subscription.ID, ShareID: 12, IP: "192.0.2.11", Count: 9},
		{SubcriptionID: subscription.ID + 1, ShareID: 13, IP: otherIP, Count: 2},
	} {
		if err := database.DB.Create(&log).Error; err != nil {
			t.Fatal(err)
		}
	}
	path := fmt.Sprintf("/api/v1/subcription/%d/access-logs", subscription.ID)
	if response := mcpRequest(t, router, http.MethodGet, path, "", nil); response.Code != http.StatusForbidden {
		t.Fatalf("anonymous access logs status = %d", response.Code)
	}

	headers := map[string]string{"Authorization": "Bearer " + token}
	get := func(path string) []byte {
		t.Helper()
		response := mcpRequest(t, router, http.MethodGet, path, "", headers)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", path, response.Code)
		}
		return response.Body.Bytes()
	}
	if body := get("/api/v1/subcription/get?includeLogs=false"); bytes.Contains(body, []byte(loggedIP)) {
		t.Fatal("subscription list included logs without requesting them")
	}
	demo := models.IsDemoMode()
	legacy := get("/api/v1/subcription/get")
	if bytes.Contains(legacy, []byte(loggedIP)) == demo {
		t.Fatal("legacy subscription list did not apply access log visibility")
	}
	logs := get(path)
	if demo {
		if bytes.Contains(logs, []byte(loggedIP)) || !bytes.Contains(logs, []byte("演示模式")) {
			t.Fatal("demo access logs request was not restricted")
		}
		return
	}
	if !bytes.Contains(logs, []byte(loggedIP)) || bytes.Contains(logs, []byte(otherIP)) {
		t.Fatal("access log endpoint did not return only the selected subscription's logs")
	}

	for _, test := range []struct {
		path  string
		total int64
		ip    string
	}{
		{path + "?page=1&pageSize=1&sortBy=count&sortOrder=desc", 2, "192.0.2.11"},
		{"/api/v1/shares/logs?shareId=11&page=1&pageSize=1", 1, loggedIP},
	} {
		var response struct {
			Code int
			Data models.AccessLogPage
		}
		if err := json.Unmarshal(get(test.path), &response); err != nil || response.Code != http.StatusOK ||
			response.Data.Total != test.total || len(response.Data.Items) != 1 || response.Data.Items[0].IP != test.ip {
			t.Fatalf("unexpected access log page for %s: %+v, err = %v", test.path, response, err)
		}
	}
	var invalid struct{ Code int }
	if err := json.Unmarshal(get(path+"?page=1&pageSize=101"), &invalid); err != nil || invalid.Code != http.StatusBadRequest {
		t.Fatalf("oversized page returned %+v, err = %v", invalid, err)
	}
}
