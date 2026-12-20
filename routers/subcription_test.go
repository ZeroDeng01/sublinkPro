package routers

import (
	"bytes"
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
	for _, log := range []models.SubLogs{
		{SubcriptionID: subscription.ID, IP: loggedIP, Count: 4},
		{SubcriptionID: subscription.ID + 1, IP: otherIP, Count: 2},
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
}
