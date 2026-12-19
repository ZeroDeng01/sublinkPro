package mcp

import (
	"context"
	"errors"
	"slices"
	"time"

	"sublink/models"
	"sublink/services"
	"sublink/services/scheduler"
	"sublink/services/unlock"
)

type checkProfileSummary struct {
	ID          int        `json:"id"`
	Name        string     `json:"name"`
	Mode        string     `json:"mode"`
	Enabled     bool       `json:"scheduled"`
	Cron        string     `json:"cronExpr"`
	Groups      []string   `json:"groups"`
	Tags        []string   `json:"tags"`
	DetectIP    bool       `json:"detectCountry"`
	Quality     bool       `json:"detectQuality"`
	Unlock      bool       `json:"detectUnlock"`
	Providers   []string   `json:"unlockProviders"`
	LastRunTime *time.Time `json:"lastRunTime"`
	NextRunTime *time.Time `json:"nextRunTime"`
}

func summarizeCheckProfile(p models.NodeCheckProfile) checkProfileSummary {
	return checkProfileSummary{
		ID: p.ID, Name: p.Name, Mode: p.Mode, Enabled: p.Enabled, Cron: p.CronExpr,
		Groups: p.GetGroups(), Tags: p.GetTags(), DetectIP: p.DetectCountry, Quality: p.DetectQuality,
		Unlock: p.DetectUnlock, Providers: p.GetUnlockProviders(), LastRunTime: p.LastRunTime, NextRunTime: p.NextRunTime,
	}
}

type checkMeta struct {
	Providers []models.UnlockProviderMeta       `json:"unlockProviders"`
	Statuses  []models.UnlockStatusMeta         `json:"unlockStatuses"`
	Variables []models.UnlockRenameVariableMeta `json:"unlockRenameVariables"`
	Fields    []models.NodeConditionFieldMeta   `json:"conditionFields"`
}

type checkJobInput struct {
	ID                int      `json:"id,omitempty" jsonschema:"Omit to create a job"`
	Name              string   `json:"name"`
	ProfileID         int      `json:"profileId"`
	Enabled           bool     `json:"enabled"`
	Trigger           string   `json:"trigger" jsonschema:"scheduled or airport_update"`
	CronExpr          string   `json:"cronExpr,omitempty"`
	Scope             string   `json:"scope" jsonschema:"all or filtered"`
	AirportIDs        []int    `json:"airportIds,omitempty"`
	Groups            []string `json:"groups,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	UpdateBeforeCheck bool     `json:"updateBeforeCheck,omitempty"`
}

type checkJobSummary struct {
	checkJobInput
	Running     bool       `json:"running"`
	Legacy      bool       `json:"legacy"`
	Failed      bool       `json:"lastRunFailed"`
	LastRunTime *time.Time `json:"lastRunTime"`
	NextRunTime *time.Time `json:"nextRunTime"`
}

func summarizeCheckJob(job models.NodeCheckJob) checkJobSummary {
	return checkJobSummary{
		checkJobInput: checkJobInput{
			ID: job.ID, Name: job.Name, ProfileID: job.ProfileID, Enabled: job.Enabled, Trigger: job.Trigger,
			CronExpr: job.CronExpr, Scope: job.Scope, AirportIDs: job.AirportIDs, Groups: job.Groups, Tags: job.Tags,
			UpdateBeforeCheck: job.UpdateBeforeCheck,
		},
		Running: scheduler.NodeCheckJobRunning(job.ID), Failed: job.LastError != "", LastRunTime: job.LastRunTime,
		NextRunTime: scheduler.GetSchedulerManager().NodeCheckJobNextRun(job.ID),
	}
}

type runNodeCheckInput struct {
	ProfileID int      `json:"profileId"`
	Scope     string   `json:"scope,omitempty" jsonschema:"profile (default), all, filtered, or nodes"`
	NodeIDs   []int    `json:"nodeIds,omitempty"`
	Groups    []string `json:"groups,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}

func (s *Server) registerNodeChecks() {
	const module = "node_checks"
	addRead(s, "node_checks_meta", "List detection providers, result statuses, and condition fields.", module,
		func(context.Context, requestState, noArguments) (checkMeta, error) {
			keys := unlock.ListRegisteredUnlockProviders()
			providers := make([]models.UnlockProviderMeta, 0, len(keys))
			for _, key := range keys {
				providers = append(providers, models.GetUnlockProviderMeta(key))
			}
			return checkMeta{providers, models.GetUnlockStatusMetas(), models.BuildUnlockRenameVariables(keys), models.GetNodeConditionFields()}, nil
		})
	addRead(s, "node_check_profiles_list", "List node detection profiles and their schedule.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[checkProfileSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[checkProfileSummary]{}, err
			}
			profiles, err := (&models.NodeCheckProfile{}).List()
			items := make([]checkProfileSummary, 0, len(profiles))
			for _, p := range profiles {
				items = append(items, summarizeCheckProfile(p))
			}
			return memoryPage(input, items), err
		})
	addRead(s, "node_check_profiles_get", "Read a node detection profile by ID.", module,
		func(_ context.Context, _ requestState, input resourceID) (checkProfileSummary, error) {
			if input.ID <= 0 {
				return checkProfileSummary{}, errArgument
			}
			profile, err := models.GetNodeCheckProfileByID(input.ID)
			if err != nil {
				return checkProfileSummary{}, err
			}
			return summarizeCheckProfile(*profile), nil
		})
	addTool(s, "node_check_profiles_save", "Create or update a detection profile and its optional schedule.", requirement{module, "write"}, toolEffects{openWorld: true}, saveNodeCheckProfile)
	addTool(s, "node_check_profiles_delete", "Delete a detection profile that is not referenced by an airport or job.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			defer scheduler.LockNodeCheckConfig()()
			err := scheduler.DeleteNodeCheckProfileConfig(input.ID)
			if errors.Is(err, scheduler.ErrNodeCheckProfileInUse) {
				err = errConflict
			}
			return changeResult{OK: err == nil}, err
		})
	addRead(s, "node_check_jobs_list", "List automatic detection jobs, including legacy profile schedules.", module, listCheckJobs)
	addTool(s, "node_checks_run", "Start a saved node detection profile in a background task.", requirement{module, "write"}, toolEffects{openWorld: true}, runNodeCheck)
	addTool(s, "node_check_jobs_save", "Create or replace a standalone detection schedule or airport-update job.", requirement{module, "write"}, toolEffects{openWorld: true}, saveCheckJob)
	addTool(s, "node_check_jobs_delete", "Delete a standalone detection job and its schedule.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			defer scheduler.LockNodeCheckConfig()()
			err := scheduler.DeleteNodeCheckJobConfig(input.ID)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "node_check_jobs_run", "Start an existing detection job immediately. Use jobs list for its latest state.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, state requestState, input resourceID) (changeResult, error) {
			if input.ID == 0 {
				return changeResult{}, errArgument
			}
			if input.ID < 0 {
				_, err := runNodeCheck(ctx, state, runNodeCheckInput{ProfileID: -input.ID})
				return changeResult{OK: err == nil}, err
			}
			defer scheduler.LockNodeCheckConfig()()
			job, err := models.GetNodeCheckJob(input.ID)
			if err != nil {
				return changeResult{}, err
			}
			if job.UpdateBeforeCheck && !state.permissions.allows("airports", "write") {
				return changeResult{}, errDenied
			}
			err = scheduler.StartNodeCheckJob(input.ID, models.TaskTriggerManual, 0)
			return changeResult{OK: err == nil}, err
		})
}

func listCheckJobs(_ context.Context, _ requestState, input pageInput) (pageResult[checkJobSummary], error) {
	if err := input.normalize(); err != nil {
		return pageResult[checkJobSummary]{}, err
	}
	jobs, err := models.ListNodeCheckJobs()
	if err != nil {
		return pageResult[checkJobSummary]{}, err
	}
	profiles, err := (&models.NodeCheckProfile{}).List()
	if err != nil {
		return pageResult[checkJobSummary]{}, err
	}
	items := make([]checkJobSummary, 0, len(jobs))
	for _, job := range jobs {
		items = append(items, summarizeCheckJob(job))
	}
	for _, p := range profiles {
		if p.Enabled || p.CronExpr != "" {
			scope := "all"
			if p.Groups != "" || p.Tags != "" {
				scope = "filtered"
			}
			items = append(items, checkJobSummary{
				checkJobInput: checkJobInput{ID: -p.ID, Name: p.Name, ProfileID: p.ID, Enabled: p.Enabled, Trigger: "scheduled",
					CronExpr: p.CronExpr, Scope: scope, Groups: p.GetGroups(), Tags: p.GetTags()},
				Legacy: true, LastRunTime: p.LastRunTime, NextRunTime: p.NextRunTime,
			})
		}
	}
	return memoryPage(input, items), nil
}

func saveCheckJob(_ context.Context, state requestState, input checkJobInput) (checkJobSummary, error) {
	if input.ID < 0 {
		return checkJobSummary{}, errArgument
	}
	if input.UpdateBeforeCheck && !state.permissions.allows("airports", "write") {
		return checkJobSummary{}, errDenied
	}
	job := models.NodeCheckJob{
		Name: input.Name, ProfileID: input.ProfileID, Enabled: input.Enabled, Trigger: input.Trigger,
		CronExpr: input.CronExpr, Scope: input.Scope, AirportIDs: input.AirportIDs, Groups: input.Groups,
		Tags: input.Tags, UpdateBeforeCheck: input.UpdateBeforeCheck,
	}
	if err := job.Validate(); err != nil {
		return checkJobSummary{}, errArgument
	}
	defer scheduler.LockNodeCheckConfig()()
	if err := scheduler.SaveNodeCheckJobConfig(input.ID, &job); err != nil {
		return checkJobSummary{}, err
	}
	return summarizeCheckJob(job), nil
}

func runNodeCheck(_ context.Context, state requestState, input runNodeCheckInput) (taskIDResult, error) {
	if input.ProfileID <= 0 {
		return taskIDResult{}, errArgument
	}
	profile, err := models.GetNodeCheckProfileByID(input.ProfileID)
	if err != nil {
		return taskIDResult{}, err
	}
	nodes, err := resolveCheckTargets(profile, input)
	if err != nil {
		return taskIDResult{}, err
	}
	if len(nodes) == 0 {
		return taskIDResult{}, errConflict
	}
	task, ctx, err := services.GetTaskManager().CreateMCPTask(models.TaskTypeSpeedTest, profile.Name, models.TaskTriggerManual, len(nodes), state.id)
	if err != nil {
		return taskIDResult{}, err
	}
	go scheduler.RunManualNodeCheckTask(ctx, task.ID, profile, nodes)
	return taskIDResult{TaskID: task.ID}, nil
}

func resolveCheckTargets(profile *models.NodeCheckProfile, input runNodeCheckInput) ([]models.Node, error) {
	if input.Scope == "nodes" {
		if !validIDs(input.NodeIDs) || len(input.Groups)+len(input.Tags) != 0 {
			return nil, errArgument
		}
		ids := slices.Compact(input.NodeIDs)
		nodes := make([]models.Node, 0, len(ids))
		for i, id := range ids {
			if slices.Contains(ids[:i], id) {
				continue
			}
			node := models.Node{ID: id}
			if err := node.GetByID(); err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		}
		return nodes, nil
	}
	if len(input.NodeIDs) != 0 {
		return nil, errArgument
	}
	scope := models.NodeCheckJob{Name: "manual", ProfileID: input.ProfileID, Trigger: "airport_update",
		Scope: input.Scope, Groups: input.Groups, Tags: input.Tags}
	if input.Scope == "" || input.Scope == "profile" {
		if len(input.Groups)+len(input.Tags) != 0 {
			return nil, errArgument
		}
		scope.Groups, scope.Tags = profile.GetGroups(), profile.GetTags()
		return scheduler.ResolveNodeCheckJobNodes(scope, nil)
	}
	if err := scope.Validate(); err != nil {
		return nil, errArgument
	}
	return scheduler.ResolveNodeCheckJobNodes(scope, nil)
}
