package mcp

import (
	"context"
	"strings"

	"sublink/models"
)

type groupSortInput struct {
	Group string `json:"group"`
}

type groupSortList struct {
	Items []models.GroupInfo `json:"items"`
}

func (s *Server) registerGroupSort() {
	const module = "airports"
	addRead(s, "airport_groups_list", "List node groups and their airport counts.", module,
		func(context.Context, requestState, noArguments) (groupSortList, error) {
			return groupSortList{Items: models.GetAllGroupInfos()}, nil
		})
	addRead(s, "airport_groups_get", "Get the airports and their current ordering within a node group.", module,
		func(_ context.Context, _ requestState, input groupSortInput) (models.GroupDetailResponse, error) {
			if strings.TrimSpace(input.Group) == "" {
				return models.GroupDetailResponse{}, errArgument
			}
			group, err := models.GetGroupDetail(input.Group)
			if err != nil {
				return models.GroupDetailResponse{}, err
			}
			return *group, nil
		})
	addTool(s, "airport_groups_sort", "Replace the airport order entries for a node group.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input models.SaveGroupAirportSortsRequest) (changeResult, error) {
			if strings.TrimSpace(input.GroupName) == "" || len(input.AirportSorts) > 100 {
				return changeResult{}, errArgument
			}
			group, err := models.GetGroupDetail(input.GroupName)
			if err != nil {
				return changeResult{}, err
			}
			airports := make(map[int]bool, len(group.Airports))
			for _, airport := range group.Airports {
				airports[airport.AirportID] = true
			}
			for _, sort := range input.AirportSorts {
				if !airports[sort.AirportID] {
					return changeResult{}, errArgument
				}
				delete(airports, sort.AirportID)
			}
			err = models.SaveGroupAirportSorts(input.GroupName, input.AirportSorts)
			return changeResult{OK: err == nil}, err
		})
}
