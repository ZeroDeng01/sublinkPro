package mcp

import (
	"context"
	"errors"
	"slices"
	"strings"

	"sublink/dto"
	"sublink/models"
	"sublink/services"
)

type subscriptionSummary struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (s *Server) registerSubscriptions() {
	addRead(s, "subscriptions_preview", "Preview the effective nodes and names in a saved subscription without returning connection links.", "subscriptions", previewSubscription)
	addTool(s, "subscriptions_set_order", "Set relative sort positions of selected nodes, groups or airports in a subscription.", requirement{"subscriptions", "write"}, toolEffects{idempotent: true}, setSubscriptionOrder)
	addRead(s, "subscriptions_get", "Read a subscription's name and current ordered selection.", "subscriptions",
		func(ctx context.Context, _ requestState, input subscriptionID) (subscriptionDetail, error) {
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return subscriptionDetail{}, err
			}
			selection, err := models.GetSubscriptionSelection(ctx, sub.ID)
			result := subscriptionDetail{
				subscriptionSummary: subscriptionSummary{ID: sub.ID, Name: sub.Name},
				NodeIDs:             selection.NodeIDs, Groups: selection.Groups, AirportIDs: selection.AirportIDs, ScriptIDs: selection.ScriptIDs,
			}
			return result, err
		})

	addSensitiveRead(s, "subscriptions_export_link", "Export the default enabled share URL for a subscription.", "subscriptions",
		func(_ context.Context, state requestState, input subscriptionID) (shareLink, error) {
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return shareLink{}, err
			}
			share, err := models.GetDefaultShareForSubscription(sub.ID)
			if err != nil {
				return shareLink{}, err
			}
			return exportShareLink(state, *share)
		})
	addRead(s, "subscriptions_list", "List subscription IDs and names.", "subscriptions",
		func(_ context.Context, _ requestState, input pageInput) (pageResult[subscriptionSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[subscriptionSummary]{}, err
			}
			var subscription models.Subcription
			subs, total, err := subscription.ListPaginated(input.Page, input.PageSize)
			if err != nil {
				return pageResult[subscriptionSummary]{}, err
			}
			items := make([]subscriptionSummary, 0, len(subs))
			for _, sub := range subs {
				items = append(items, subscriptionSummary{ID: sub.ID, Name: sub.Name})
			}
			return pageResult[subscriptionSummary]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
		})
}

type subscriptionPreviewInput struct {
	pageInput
	ID int `json:"id"`
}

type subscriptionOrderInput struct {
	ID    int                     `json:"id"`
	Items []subscriptionOrderItem `json:"items"`
}

type subscriptionOrderItem struct {
	Kind string `json:"kind" jsonschema:"One of node, group, airport"`
	ID   int    `json:"id,omitempty" jsonschema:"The selected node or airport ID"`
	Name string `json:"name,omitempty" jsonschema:"The selected group name"`
	Sort int    `json:"sort"`
}

func previewSubscription(_ context.Context, _ requestState, input subscriptionPreviewInput) (pageResult[nodeSummary], error) {
	var result pageResult[nodeSummary]
	if err := input.normalize(); err != nil {
		return result, err
	}
	if input.ID <= 0 {
		return result, errArgument
	}
	preview, err := services.PreviewSavedSubscription(input.ID)
	if err != nil {
		return result, err
	}
	items := make([]nodeSummary, 0, len(preview.Nodes))
	for _, entry := range preview.Nodes {
		item := summarizeNode(entry.Node)
		item.Name = entry.PreviewName
		items = append(items, item)
	}
	return memoryPage(input.pageInput, items), nil
}

func setSubscriptionOrder(ctx context.Context, _ requestState, input subscriptionOrderInput) (changeResult, error) {
	if len(input.Items) == 0 || len(input.Items) > 100 {
		return changeResult{}, errArgument
	}
	sub, err := lookupSubscription(input.ID)
	if err != nil {
		return changeResult{}, err
	}
	targets, err := models.GetSubscriptionSelection(ctx, sub.ID)
	if err != nil {
		return changeResult{}, err
	}
	items := make([]dto.NodeSortItem, 0, len(input.Items))
	for _, item := range input.Items {
		group, airport := item.Kind == "group", item.Kind == "airport"
		if item.Sort < 0 {
			return changeResult{}, errArgument
		}
		switch {
		case group && slices.Contains(targets.Groups, item.Name),
			airport && slices.Contains(targets.AirportIDs, item.ID),
			item.Kind == "node" && slices.Contains(targets.NodeIDs, item.ID):
		default:
			return changeResult{}, errArgument
		}
		items = append(items, dto.NodeSortItem{ID: item.ID, Name: item.Name, Sort: item.Sort, IsGroup: &group, IsAirport: &airport})
	}
	err = sub.Sort(dto.SubcriptionNodeSortUpdate{ID: sub.ID, NodeSort: items})
	return changeResult{OK: err == nil}, err
}

type subscriptionID struct {
	ID int `json:"id"`
}

type subscriptionTargets struct {
	NodeIDs    []int    `json:"nodeIds,omitempty"`
	Groups     []string `json:"groups,omitempty"`
	AirportIDs []int    `json:"airportIds,omitempty"`
}

type subscriptionDetail struct {
	subscriptionSummary
	NodeIDs    []int    `json:"nodeIds"`
	Groups     []string `json:"groups"`
	AirportIDs []int    `json:"airportIds"`
	ScriptIDs  []int    `json:"scriptIds"`
}

type subscriptionCreate struct {
	subscriptionTargets
	Name string `json:"name"`
}

type subscriptionUpdate struct {
	subscriptionID
	subscriptionTargets
	Name *string `json:"name,omitempty"`
}

type subscriptionSort struct {
	subscriptionID
	SortBy    string `json:"sortBy" jsonschema:"One of source, name, protocol, delay, speed, country"`
	SortOrder string `json:"sortOrder" jsonschema:"Either asc or desc"`
}

func (s *Server) registerSubscriptionWrites() {
	const module = "subscriptions"
	addTool(s, "subscriptions_create", "Create a subscription from selected node IDs, groups, or airport IDs.",
		requirement{module, "write"}, toolEffects{}, createSubscription)
	addTool(s, "subscriptions_update", "Change a subscription's name or selection. Omit fields to retain them and use an empty list to clear a selection.",
		requirement{module, "write"}, toolEffects{idempotent: true}, updateSubscription)
	addTool(s, "subscriptions_delete", "Delete a subscription and its shares.",
		requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input subscriptionID) (subscriptionID, error) {
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return subscriptionID{}, err
			}
			return input, sub.Del()
		})
	addTool(s, "subscriptions_copy", "Copy a subscription, its selection and rules into a new subscription.",
		requirement{module, "write"}, toolEffects{}, func(_ context.Context, _ requestState, input subscriptionID) (subscriptionSummary, error) {
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return subscriptionSummary{}, err
			}
			copy, err := sub.Copy()
			if err != nil {
				return subscriptionSummary{}, err
			}
			return subscriptionSummary{ID: copy.ID, Name: copy.Name}, nil
		})
	addTool(s, "subscriptions_sort", "Sort the direct node selection of a subscription.",
		requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input subscriptionSort) (subscriptionID, error) {
			if !slices.Contains([]string{"source", "name", "protocol", "delay", "speed", "country"}, input.SortBy) ||
				!slices.Contains([]string{"asc", "desc"}, input.SortOrder) {
				return subscriptionID{}, errArgument
			}
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return subscriptionID{}, err
			}
			return input.subscriptionID, sub.BatchSort(input.SortBy, input.SortOrder)
		})
}

func lookupSubscription(id int) (*models.Subcription, error) {
	if id <= 0 {
		return nil, errArgument
	}
	return models.GetSubcriptionByID(id)
}

func createSubscription(ctx context.Context, _ requestState, input subscriptionCreate) (subscriptionSummary, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 191 {
		return subscriptionSummary{}, errArgument
	}
	selection, err := normalizeTargets(input.subscriptionTargets)
	if err != nil {
		return subscriptionSummary{}, err
	}
	sub := models.Subcription{Name: name, RefreshUsageOnRequest: true}
	if err := sub.SaveSubscription(ctx, selection); err != nil {
		return subscriptionSummary{}, subscriptionError(err)
	}
	return subscriptionSummary{ID: sub.ID, Name: sub.Name}, nil
}

func updateSubscription(ctx context.Context, _ requestState, input subscriptionUpdate) (subscriptionSummary, error) {
	if input.ID <= 0 || (input.Name == nil && input.NodeIDs == nil && input.Groups == nil && input.AirportIDs == nil) {
		return subscriptionSummary{}, errArgument
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 191 {
			return subscriptionSummary{}, errArgument
		}
		input.Name = &name
	}
	selection, err := normalizeTargets(input.subscriptionTargets)
	if err != nil {
		return subscriptionSummary{}, err
	}
	sub, err := models.PatchSubscription(ctx, input.ID, input.Name, selection)
	return subscriptionSummary{ID: sub.ID, Name: sub.Name}, subscriptionError(err)
}

func normalizeTargets(input subscriptionTargets) (models.SubscriptionSelection, error) {
	var selection models.SubscriptionSelection
	for _, ids := range [][]int{input.NodeIDs, input.AirportIDs} {
		if len(ids) > 0 && !validIDs(ids) {
			return selection, errArgument
		}
	}
	if len(input.Groups) > 100 || slices.ContainsFunc(input.Groups, func(group string) bool { return strings.TrimSpace(group) == "" || len(group) > 191 }) {
		return selection, errArgument
	}
	if input.NodeIDs != nil {
		selection.NodeIDs = make([]int, 0, len(input.NodeIDs))
		seen := make(map[string]bool, len(input.NodeIDs))
		for _, id := range input.NodeIDs {
			node := models.Node{ID: id}
			if err := node.GetByID(); err != nil {
				return selection, err
			}
			if !seen[node.Name] {
				selection.NodeIDs = append(selection.NodeIDs, id)
				seen[node.Name] = true
			}
		}
	}
	selection.Groups = uniqueSelection(input.Groups)
	selection.AirportIDs = uniqueSelection(input.AirportIDs)
	return selection, nil
}

func uniqueSelection[T comparable](items []T) []T {
	if items == nil {
		return nil
	}
	seen := make(map[T]bool, len(items))
	result := make([]T, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}

func subscriptionError(err error) error {
	switch {
	case errors.Is(err, models.ErrSubscriptionNameTaken):
		return errConflict
	case errors.Is(err, models.ErrSubscriptionSelection):
		return errArgument
	default:
		return err
	}
}
