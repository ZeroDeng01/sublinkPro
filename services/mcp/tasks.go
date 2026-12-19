package mcp

import (
	"context"
	"slices"
	"strings"
	"time"

	"sublink/models"
	"sublink/services"

	"gorm.io/gorm"
)

type taskIDResult struct {
	TaskID string `json:"taskId"`
}

type taskSummary struct {
	ID          string             `json:"id"`
	Type        models.TaskType    `json:"type"`
	Status      models.TaskStatus  `json:"status"`
	Trigger     models.TaskTrigger `json:"trigger"`
	Progress    int                `json:"progress"`
	Total       int                `json:"total"`
	StartedAt   *time.Time         `json:"startedAt,omitempty"`
	CompletedAt *time.Time         `json:"completedAt,omitempty"`
}

func summarizeTask(task models.Task) taskSummary {
	return taskSummary{
		ID: task.ID, Type: task.Type, Status: task.Status, Trigger: task.Trigger,
		Progress: task.Progress, Total: task.Total, StartedAt: task.StartedAt, CompletedAt: task.CompletedAt,
	}
}

type taskInput struct {
	TaskID string `json:"taskId"`
}

type taskListInput struct {
	pageInput
	Status  string `json:"status,omitempty"`
	Type    string `json:"type,omitempty"`
	Trigger string `json:"trigger,omitempty"`
}
type taskTrafficInput struct {
	pageInput
	TaskID string `json:"taskId"`
	Group  string `json:"group,omitempty"`
	Source string `json:"source,omitempty"`
	Search string `json:"search,omitempty"`
}

type taskStats struct {
	Counts map[string]int64 `json:"counts"`
}

type taskCleanupInput struct {
	Before time.Time `json:"before" jsonschema:"Cutoff time for finished tasks in RFC 3339 format"`
}

type taskCleanupResult struct {
	Affected int64 `json:"affected"`
}

func (s *Server) registerTasks() {
	addRead(s, "tasks_list", "List tasks with optional status, type and trigger filters.", "tasks", listTasks)
	addRead(s, "tasks_traffic", "Read per-node traffic totals for a task with filters and pagination.", "tasks",
		func(_ context.Context, _ requestState, input taskTrafficInput) (services.TaskTrafficResult, error) {
			if err := input.normalize(); err != nil {
				return services.TaskTrafficResult{}, err
			}
			task, err := lookupTask(input.TaskID)
			if err != nil {
				return services.TaskTrafficResult{}, err
			}
			return services.ReadTaskTraffic(task, services.TaskTrafficFilter{
				Group: input.Group, Source: input.Source, Search: input.Search, Page: input.Page, PageSize: input.PageSize,
			})
		})
	addRead(s, "tasks_get", "Read a task's current progress and status.", "tasks",
		func(_ context.Context, _ requestState, input taskInput) (taskSummary, error) {
			task, err := lookupTask(input.TaskID)
			return summarizeTask(task), err
		})
	const ownTaskTool = "tasks_get_own"
	addRead(s, ownTaskTool, "Read the progress of a task started by this credential.", "tasks",
		func(_ context.Context, state requestState, input taskInput) (taskSummary, error) {
			return ownTask(state, input)
		})
	own := s.tools[ownTaskTool]
	own.alternatives = []requirement{{"airports", "write"}, {"tags", "write"}, {"node_checks", "write"}, {"backups", "write"}, {"backup_transfer", "write"}, {"recovery", "write"}}
	s.tools[ownTaskTool] = own
	addRead(s, "tasks_stats", "Read task counts by status.", "tasks", func(_ context.Context, _ requestState, _ noArguments) (taskStats, error) {
		return taskStats{Counts: models.GetTaskStats()}, nil
	})
	addRead(s, "tasks_running", "List currently running tasks and their progress.", "tasks",
		func(_ context.Context, _ requestState, input pageInput) (pageResult[taskSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[taskSummary]{}, err
			}
			tasks := services.GetTaskManager().GetRunningTasksInfo()
			slices.SortFunc(tasks, func(a, b models.Task) int { return strings.Compare(a.ID, b.ID) })
			items := make([]taskSummary, 0, len(tasks))
			for _, task := range tasks {
				items = append(items, summarizeTask(task))
			}
			return memoryPage(input, items), nil
		})
	addTool(s, "tasks_clean_history", "Remove finished task history older than an explicit cutoff.", requirement{"tasks", "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input taskCleanupInput) (taskCleanupResult, error) {
			if input.Before.IsZero() || input.Before.After(time.Now()) {
				return taskCleanupResult{}, errArgument
			}
			count, err := models.CleanupOldTasks(input.Before)
			return taskCleanupResult{Affected: count}, err
		})

	addTool(s, "tasks_stop", "Stop an active task.", requirement{"tasks", "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input taskInput) (taskIDResult, error) {
			if _, err := lookupTask(input.TaskID); err != nil {
				return taskIDResult{}, err
			}
			if err := services.GetTaskManager().CancelTask(input.TaskID); err != nil {
				return taskIDResult{}, errConflict
			}
			return taskIDResult(input), nil
		})
}

func ownTask(state requestState, input taskInput) (taskSummary, error) {
	task, err := lookupTask(input.TaskID)
	if err != nil {
		return taskSummary{}, err
	}
	if task.MCPCredentialID != state.id {
		return taskSummary{}, gorm.ErrRecordNotFound
	}
	return summarizeTask(task), nil
}

func lookupTask(id string) (models.Task, error) {
	if len(id) == 0 || len(id) > 64 {
		return models.Task{}, errArgument
	}
	return services.GetTaskManager().TaskInfo(id)
}

func listTasks(_ context.Context, _ requestState, input taskListInput) (pageResult[taskSummary], error) {
	var result pageResult[taskSummary]
	if err := input.normalize(); err != nil {
		return result, err
	}
	tasks, total, err := models.ListTasks(models.TaskFilter{Status: input.Status, Type: input.Type, Trigger: input.Trigger}, input.Page, input.PageSize)
	if err != nil {
		return result, err
	}
	live := services.GetTaskManager().GetRunningTasksInfo()
	items := make([]taskSummary, 0, len(tasks))
	for _, task := range tasks {
		if idx := slices.IndexFunc(live, func(current models.Task) bool { return current.ID == task.ID }); idx >= 0 {
			task = live[idx]
		}
		items = append(items, summarizeTask(task))
	}
	return pageResult[taskSummary]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
}
