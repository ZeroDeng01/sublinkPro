package scheduler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sublink/database"
	"sublink/models"
	"sync/atomic"
	"testing"
	"time"
)

func TestTCPUnlockCancellationStopsQueuedNodes(t *testing.T) {
	setupNodeCheckJobTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 本地代理不转发请求。延迟检测全部失败，前 4 个解锁请求占满槽位后取消任务。
	var delays, unlocks atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isDelay := r.Host == "latency.test:80"
		if isDelay {
			delays.Add(1)
		} else {
			unlocks.Add(1)
		}
		if delays.Load() == 8 && unlocks.Load() == 4 {
			cancel()
		}
		if !isDelay {
			<-ctx.Done()
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()

	nodes := make([]models.Node, 8)
	for i := range nodes {
		name := fmt.Sprintf("unlock-%d", i)
		nodes[i] = models.Node{Name: name, Link: proxy.URL + "#" + name}
		if err := nodes[i].Add(); err != nil {
			t.Fatal(err)
		}
	}

	manager := &completingSubscriptionTaskManager{ctx: ctx, cancel: cancel}
	tagged := make(chan struct{})
	oldGetter, oldTags := taskManagerGetter, autoTagRulesApplier
	t.Cleanup(func() { taskManagerGetter, autoTagRulesApplier = oldGetter, oldTags })
	taskManagerGetter = func() TaskManagerInterface { return manager }
	autoTagRulesApplier = func([]models.Node, string) { close(tagged) }

	config := &SpeedTestConfig{
		Mode: "tcp", LatencyTestURL: "http://latency.test/", LatencyConcurrency: len(nodes), SpeedConcurrency: 2,
		DetectUnlock: true, UnlockProviders: []string{models.UnlockProviderClaude},
	}
	err := RunSpeedTestWithConfig(nodes, models.TaskTriggerScheduled, "cancel-unlock", config)
	// 等待测速后的异步标签处理结束，再恢复任务依赖。
	select {
	case <-tagged:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for tag processing")
	}
	if err == nil || manager.completed || ctx.Err() != context.Canceled || delays.Load() != 8 || unlocks.Load() != 4 {
		t.Fatalf("err=%v, completed=%v, delays=%d, unlocks=%d", err, manager.completed, delays.Load(), unlocks.Load())
	}
	var updated int64
	if err := database.DB.Model(&models.Node{}).Where("latency_check_at <> '' OR unlock_check_at <> ''").Count(&updated).Error; err != nil || updated != 0 {
		t.Fatalf("cancelled task updated %d nodes, err=%v", updated, err)
	}
}
