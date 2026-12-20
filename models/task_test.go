package models

import (
	"errors"
	"sync"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"

	"gorm.io/gorm"
)

func setupTaskTestDB(t *testing.T) {
	t.Helper()
	oldDB := database.DB
	db := testutil.OpenMemoryDB(t, "task")
	if err := db.AutoMigrate(&Task{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
		testutil.CloseDB(t, db)
	})
}

func TestTaskHistoryReadsPersistedResult(t *testing.T) {
	setupTaskTestDB(t)
	task := Task{
		ID: "old-completed", Status: TaskStatusCompleted, Type: TaskTypeSpeedTest,
		CreatedAt: time.Now().AddDate(0, 0, -40), Result: "original result",
	}
	if err := task.Create(); err != nil {
		t.Fatal(err)
	}

	var loaded Task
	if err := loaded.GetByID(task.ID); err != nil || loaded.Result != task.Result {
		t.Fatalf("old task unreadable: %+v, %v", loaded, err)
	}
	if err := database.DB.Model(&task).UpdateColumn("result", "persisted result").Error; err != nil {
		t.Fatal(err)
	}
	if err := loaded.GetByID(task.ID); err != nil || loaded.Result != "persisted result" {
		t.Fatalf("task detail returned a stale result: %+v, %v", loaded, err)
	}
}

func TestCleanupOldTasksDeletesOnlyOldTerminalRows(t *testing.T) {
	setupTaskTestDB(t)
	now := time.Now()
	for _, task := range []Task{
		{ID: "completed", Status: TaskStatusCompleted, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: "cancelled", Status: TaskStatusCancelled, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: "failed", Status: TaskStatusError, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: "running", Status: TaskStatusRunning, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: "pending", Status: TaskStatusPending, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: "recent", Status: TaskStatusCompleted, CreatedAt: now},
	} {
		if err := task.Create(); err != nil {
			t.Fatal(err)
		}
	}
	deleted, err := CleanupOldTasks(now.AddDate(0, 0, -30))
	if err != nil || deleted != 3 {
		t.Fatalf("deleted %d tasks: %v", deleted, err)
	}
	for _, id := range []string{"completed", "cancelled", "failed"} {
		var task Task
		if err := task.GetByID(id); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("deleted task %s still readable: %v", id, err)
		}
	}
	for _, id := range []string{"running", "pending", "recent"} {
		var task Task
		if err := task.GetByID(id); err != nil {
			t.Fatalf("task %s should remain readable: %v", id, err)
		}
	}
}

func TestTaskUpdateAfterCleanupDoesNotRestoreDeletedRow(t *testing.T) {
	for _, update := range []string{"update", "final-status", "status"} {
		t.Run(update, func(t *testing.T) {
			setupTaskTestDB(t)
			task := Task{ID: "deleted", Status: TaskStatusCompleted, CreatedAt: time.Now().AddDate(0, 0, -40)}
			if err := task.Create(); err != nil {
				t.Fatal(err)
			}
			if _, err := CleanupOldTasks(time.Now().AddDate(0, 0, -30)); err != nil {
				t.Fatal(err)
			}
			var err error
			switch update {
			case "update":
				err = task.Update()
			case "final-status":
				err = task.SyncFinalStatus()
			case "status":
				err = task.UpdateStatus(TaskStatusError, "late update")
			}
			if err != nil {
				t.Fatal(err)
			}
			var loaded Task
			if err := loaded.GetByID(task.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
				t.Fatalf("late update restored deleted task: %v", err)
			}
		})
	}
}

func TestTaskCleanupAndUpdatesRemainConsistent(t *testing.T) {
	setupTaskTestDB(t)
	task := Task{ID: "concurrent", Status: TaskStatusCompleted, CreatedAt: time.Now().AddDate(0, 0, -40)}
	if err := task.Create(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			copy := task
			if err := copy.SyncFinalStatus(); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := CleanupOldTasks(time.Now().AddDate(0, 0, -30)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var loaded Task
	if err := loaded.GetByID(task.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("deleted task remains after concurrent writes: %v", err)
	}
}

func TestCleanupFailureKeepsTask(t *testing.T) {
	setupTaskTestDB(t)
	task := Task{ID: "keep-on-error", Status: TaskStatusCompleted, CreatedAt: time.Now().AddDate(0, 0, -40)}
	if err := task.Create(); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("delete rejected")
	if err := database.DB.Callback().Delete().Before("gorm:delete").Register("test:reject-delete", func(tx *gorm.DB) {
		_ = tx.AddError(wantErr)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := CleanupOldTasks(time.Now().AddDate(0, 0, -30)); !errors.Is(err, wantErr) {
		t.Fatalf("cleanup error = %v", err)
	}
	var count int64
	if err := database.DB.Model(&Task{}).Where("id = ?", task.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("database row lost: count=%d error=%v", count, err)
	}
}
