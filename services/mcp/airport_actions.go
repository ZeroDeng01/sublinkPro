package mcp

import (
	"context"
	"slices"
	"strings"

	"sublink/models"
	"sublink/node"
	"sublink/services"
	"sublink/services/scheduler"
)

type airportBatchConfig struct {
	resourceIDs
	Group *string `json:"group,omitempty"`
	Cron  *string `json:"cronExpr,omitempty"`
}

type airportPullResult struct {
	AirportID int    `json:"airportId"`
	TaskID    string `json:"taskId,omitempty"`
	Started   bool   `json:"started"`
}

type airportPullBatch struct {
	Items []airportPullResult `json:"items"`
}

func (s *Server) registerAirportActions() {
	const module = "airports"
	addTool(s, "airports_update_batch", "Update default groups or polling schedules without changing saved connections.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input airportBatchConfig) (changeResult, error) {
			if !validIDs(input.IDs) || (input.Group == nil && input.Cron == nil) {
				return changeResult{}, errArgument
			}
			params := models.AirportBatchUpdateParams{}
			if input.Group != nil {
				if len(*input.Group) > 191 {
					return changeResult{}, errArgument
				}
				params.ApplyGroup, params.Group = true, *input.Group
			}
			if input.Cron != nil {
				cron := strings.TrimSpace(*input.Cron)
				if !scheduler.ValidAirportCron(cron) {
					return changeResult{}, errArgument
				}
				params.ApplySchedule, params.CronExpr = true, cron
			}
			_, err := scheduler.GetSchedulerManager().BatchConfigureAirports(input.IDs, params)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "airports_pull_batch", "Start a pull for up to 20 saved airport sources. The result includes each started task ID.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(_ context.Context, state requestState, input resourceIDs) (airportPullBatch, error) {
			if !validIDs(input.IDs) || len(input.IDs) > 20 {
				return airportPullBatch{}, errArgument
			}
			ids := slices.Clone(input.IDs)
			slices.Sort(ids)
			ids = slices.Compact(ids)
			airports := make([]models.Airport, 0, len(ids))
			for _, id := range ids {
				airport, err := models.GetAirportByID(id)
				if err != nil {
					return airportPullBatch{}, err
				}
				airports = append(airports, *airport)
			}
			result := airportPullBatch{Items: make([]airportPullResult, 0, len(airports))}
			for _, airport := range airports {
				id, err := startAirportPull(state.id, airport)
				result.Items = append(result.Items, airportPullResult{airport.ID, id, err == nil})
			}
			return result, nil
		})
	addTool(s, "airports_refresh_usage", "Refresh a saved airport's traffic usage without downloading or updating its nodes.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(_ context.Context, _ requestState, input airportID) (airportSummary, error) {
			airport, err := lookupAirport(input)
			if err != nil {
				return airportSummary{}, err
			}
			if !airport.FetchUsageInfo {
				return airportSummary{}, errConflict
			}
			if _, err := node.UpdateAirportUsageInfo(airport.ID); err != nil {
				return airportSummary{}, err
			}
			airport, err = models.GetAirportByID(airport.ID)
			if err != nil {
				return airportSummary{}, err
			}
			return summarizeAirport(*airport), nil
		})
}

func startAirportPull(credentialID string, airport models.Airport) (string, error) {
	return scheduler.StartSubscriptionPull(airport, func() (*models.Task, context.Context, error) {
		return services.GetTaskManager().CreateMCPTask(models.TaskTypeSubUpdate, airport.Name, models.TaskTriggerManual, 0, credentialID)
	})
}
