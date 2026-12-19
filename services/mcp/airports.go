package mcp

import (
	"context"
	"time"

	"sublink/models"
	"sublink/services/scheduler"
)

type airportID struct {
	ID int `json:"id"`
}

type airportSummary struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Group         string     `json:"group"`
	Enabled       bool       `json:"enabled"`
	CronExpr      string     `json:"cronExpr"`
	NodeCount     int        `json:"nodeCount"`
	UsageTotal    int64      `json:"usageTotal"`
	UsageUpload   int64      `json:"usageUpload"`
	UsageDownload int64      `json:"usageDownload"`
	UsageExpiry   int64      `json:"usageExpiry"`
	LastRun       *time.Time `json:"lastRun,omitempty"`
}

func summarizeAirport(airport models.Airport) airportSummary {
	return airportSummary{
		ID: airport.ID, Name: airport.Name, Group: airport.Group, Enabled: airport.Enabled, CronExpr: airport.CronExpr,
		NodeCount: airport.NodeCount, UsageTotal: airport.UsageTotal, UsageUpload: airport.UsageUpload,
		UsageDownload: airport.UsageDownload, UsageExpiry: airport.UsageExpire, LastRun: airport.LastRunTime,
	}
}

func (s *Server) registerAirports() {
	addTool(s, "airports_delete", "Remove an airport and its schedules while retaining the nodes it imported.", requirement{"airports", "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input airportID) (changeResult, error) {
			airport, err := lookupAirport(input)
			if err != nil {
				return changeResult{}, err
			}
			if err := airport.Del(); err != nil {
				return changeResult{}, err
			}
			scheduler.GetSchedulerManager().RemoveJob(airport.ID)
			return changeResult{OK: true}, nil
		})
	addRead(s, "airports_list", "List airport summaries and usage without connection credentials.", "airports",
		func(_ context.Context, _ requestState, input pageInput) (pageResult[airportSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[airportSummary]{}, err
			}
			var airport models.Airport
			rows, total, err := airport.ListPaginated(input.Page, input.PageSize)
			if err != nil {
				return pageResult[airportSummary]{}, err
			}
			items := make([]airportSummary, 0, len(rows))
			for _, row := range rows {
				items = append(items, summarizeAirport(row))
			}
			return pageResult[airportSummary]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
		})
	addRead(s, "airports_get", "Read an airport's schedule and usage by ID.", "airports",
		func(_ context.Context, _ requestState, input airportID) (airportSummary, error) {
			airport, err := lookupAirport(input)
			if err != nil {
				return airportSummary{}, err
			}
			return summarizeAirport(*airport), nil
		})
	addTool(s, "airports_pull", "Start a background pull using an airport's saved connection.", requirement{"airports", "write"}, toolEffects{openWorld: true},
		func(_ context.Context, state requestState, input airportID) (taskIDResult, error) {
			airport, err := lookupAirport(input)
			if err != nil {
				return taskIDResult{}, err
			}
			id, err := startAirportPull(state.id, *airport)
			return taskIDResult{TaskID: id}, err
		})
}

func lookupAirport(input airportID) (*models.Airport, error) {
	if input.ID <= 0 {
		return nil, errArgument
	}
	return models.GetAirportByID(input.ID)
}
