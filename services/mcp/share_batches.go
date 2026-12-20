package mcp

import (
	"context"
	"errors"

	"sublink/models"

	"gorm.io/gorm"
)

type shareBatchCreate struct {
	Items []shareCreateInput `json:"items"`
}

type shareBatchUpdate struct {
	Items []shareUpdateInput `json:"items"`
}

type shareBatchItem struct {
	Index int    `json:"index"`
	ID    int    `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

type shareBatchResult struct {
	Items []shareBatchItem `json:"items"`
}

type shareAccessLog struct {
	ID     int    `json:"id"`
	Date   string `json:"date"`
	Region string `json:"region"`
	Count  int    `json:"count"`
}

func (s *Server) registerShareBatches() {
	const module = sharingModule
	addRead(s, "shares_access_logs", "Read access log timestamps, regions and counts without client IP addresses.", module,
		func(ctx context.Context, _ requestState, input shareDeviceList) (pageResult[shareAccessLog], error) {
			if err := input.normalize(); err != nil {
				return pageResult[shareAccessLog]{}, err
			}
			if _, err := lookupShare(input.ShareID); err != nil {
				return pageResult[shareAccessLog]{}, err
			}
			logs, total, err := models.ListShareAccessLogs(ctx, input.ShareID, input.Page, input.PageSize)
			if err != nil {
				return pageResult[shareAccessLog]{}, err
			}
			items := make([]shareAccessLog, 0, len(logs))
			for _, entry := range logs {
				items = append(items, shareAccessLog{ID: entry.ID, Date: entry.Date, Region: entry.Addr, Count: entry.Count})
			}
			return pageResult[shareAccessLog]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
		})
	addTool(s, "shares_create_batch", "Create up to 100 shares and report each item's result without returning tokens.", requirement{module, "write"}, toolEffects{},
		func(ctx context.Context, state requestState, input shareBatchCreate) (shareBatchResult, error) {
			return runShareBatch(ctx, input.Items, func(item shareCreateInput) (int, error) {
				result, err := createShare(ctx, state, item)
				return result.ID, err
			})
		})
	addTool(s, "shares_update_batch", "Update up to 100 shares and report each item's result.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(ctx context.Context, state requestState, input shareBatchUpdate) (shareBatchResult, error) {
			return runShareBatch(ctx, input.Items, func(item shareUpdateInput) (int, error) {
				_, err := updateShare(ctx, state, item)
				return item.ID, err
			})
		})
	addTool(s, "shares_delete_batch", "Revoke and delete up to 100 non-default shares, reporting each item's result.", requirement{module, "write"}, toolEffects{destructive: true},
		func(ctx context.Context, _ requestState, input resourceIDs) (shareBatchResult, error) {
			if !validIDs(input.IDs) {
				return shareBatchResult{}, errArgument
			}
			return runShareBatch(ctx, uniqueSelection(input.IDs), func(id int) (int, error) {
				_, err := deleteShare(id)
				return id, err
			})
		})
}

func runShareBatch[T any](ctx context.Context, items []T, apply func(T) (int, error)) (shareBatchResult, error) {
	if len(items) == 0 || len(items) > 100 {
		return shareBatchResult{}, errArgument
	}
	result := shareBatchResult{Items: make([]shareBatchItem, 0, len(items))}
	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		id, err := apply(item)
		entry := shareBatchItem{Index: index, ID: id}
		switch {
		case err == nil:
		case errors.Is(err, errArgument):
			entry.Error = "INVALID_ARGUMENT"
		case errors.Is(err, errConflict):
			entry.Error = "CONFLICT"
		case errors.Is(err, gorm.ErrRecordNotFound):
			entry.Error = "NOT_FOUND"
		default:
			entry.Error = "OPERATION_FAILED"
		}
		result.Items = append(result.Items, entry)
	}
	return result, nil
}
