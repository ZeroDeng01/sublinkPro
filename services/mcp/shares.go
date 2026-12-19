package mcp

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"sublink/models"
)

const sharingModule = "sharing"

type shareSummary struct {
	ID             int        `json:"id"`
	SubscriptionID int        `json:"subscriptionId"`
	Name           string     `json:"name"`
	Enabled        bool       `json:"enabled"`
	Default        bool       `json:"default"`
	ExpireType     int        `json:"expireType"`
	ExpireDays     int        `json:"expireDays"`
	ExpireAt       *time.Time `json:"expireAt"`
	Expired        bool       `json:"expired"`
	AccessCount    int        `json:"accessCount"`
	MaxDevices     int        `json:"maxDevices"`
	DeviceCount    int        `json:"deviceCount"`
	LastAccess     *time.Time `json:"lastAccessAt"`
}

func summarizeShare(share models.SubscriptionShare) shareSummary {
	return shareSummary{
		ID: share.ID, SubscriptionID: share.SubscriptionID, Name: share.Name, Enabled: share.Enabled, Default: share.IsLegacy,
		ExpireType: share.ExpireType, ExpireDays: share.ExpireDays, ExpireAt: share.ExpireAt, Expired: share.IsExpired(),
		AccessCount: share.AccessCount, MaxDevices: share.MaxDevices, DeviceCount: share.DeviceCount, LastAccess: share.LastAccessAt,
	}
}

type shareListInput struct {
	pageInput
	SubscriptionID int    `json:"subscriptionId"`
	Keyword        string `json:"keyword,omitempty"`
}

type shareExpiry struct {
	Type int        `json:"type" jsonschema:"0 for permanent, 1 for days since creation, 2 for an exact time"`
	Days int        `json:"days,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

func (input shareExpiry) valid() bool {
	switch input.Type {
	case models.ExpireTypeNever:
		return input.Days == 0 && input.At == nil
	case models.ExpireTypeDays:
		return input.Days > 0 && input.Days <= 36500 && input.At == nil
	case models.ExpireTypeDateTime:
		return input.Days == 0 && input.At != nil && input.At.After(time.Now())
	default:
		return false
	}
}

type shareCreateInput struct {
	SubscriptionID int         `json:"subscriptionId"`
	Name           string      `json:"name"`
	Expiry         shareExpiry `json:"expiry"`
	MaxDevices     *int        `json:"maxDevices,omitempty"`
}

type shareUpdateInput struct {
	resourceID
	Name       *string      `json:"name,omitempty"`
	Expiry     *shareExpiry `json:"expiry,omitempty"`
	Enabled    *bool        `json:"enabled,omitempty"`
	MaxDevices *int         `json:"maxDevices,omitempty"`
}

type shareDeviceList struct {
	pageInput
	ShareID int `json:"shareId"`
}

type shareDeviceUpdate struct {
	ShareID  int     `json:"shareId"`
	DeviceID int     `json:"deviceId"`
	Name     *string `json:"name,omitempty"`
	Revoked  *bool   `json:"revoked,omitempty"`
}

func (s *Server) registerShares() {
	const module = sharingModule
	addRead(s, "shares_list", "List share status and policy for a subscription, with tokens omitted.", module, listShares)
	addSensitiveRead(s, "shares_export_link", "Export an enabled subscription share's private connection URL.", module,
		func(_ context.Context, state requestState, input resourceID) (shareLink, error) {
			share, err := lookupShare(input.ID)
			if err != nil {
				return shareLink{}, err
			}
			return exportShareLink(state, *share)
		})
	addTool(s, "shares_create", "Create a share and its expiry or device policy. Use the share link export tool to retrieve its connection URL.", requirement{module, "write"}, toolEffects{}, createShare)
	addTool(s, "shares_update", "Update a share's name, expiry, status or device policy.", requirement{module, "write"}, toolEffects{idempotent: true}, updateShare)
	addTool(s, "shares_delete", "Revoke and delete a non-default share.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			return deleteShare(input.ID)
		})
	addTool(s, "shares_rotate_token", "Revoke the old token and generate a replacement for a share. Use the share link export tool to retrieve the replacement URL.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			share, err := lookupShare(input.ID)
			if err != nil {
				return changeResult{}, err
			}
			token, err := models.GenerateToken()
			if err != nil {
				return changeResult{}, err
			}
			err = share.UpdateFields(map[string]any{"token": token})
			return changeResult{OK: err == nil}, err
		})
	addRead(s, "shares_devices_list", "List devices registered to a subscription share.", module,
		func(_ context.Context, _ requestState, input shareDeviceList) (pageResult[models.ShareDevice], error) {
			if err := input.normalize(); err != nil {
				return pageResult[models.ShareDevice]{}, err
			}
			if _, err := lookupShare(input.ShareID); err != nil {
				return pageResult[models.ShareDevice]{}, err
			}
			devices, err := models.ListShareDevices(input.ShareID)
			return memoryPage(input.pageInput, devices), err
		})
	addTool(s, "shares_devices_update", "Rename, revoke or re-enable a device registered to a share.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input shareDeviceUpdate) (changeResult, error) {
			if input.ShareID <= 0 || input.DeviceID <= 0 ||
				(input.Name == nil && input.Revoked == nil) || (input.Name != nil && utf8.RuneCountInString(*input.Name) > 100) {
				return changeResult{}, errArgument
			}
			err := models.UpdateShareDevice(input.ShareID, input.DeviceID, input.Revoked, input.Name)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "shares_devices_reset", "Clear registered devices and rotate the share token.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			_, err := models.ResetShareDevices(input.ID)
			return changeResult{OK: err == nil}, err
		})
}

func deleteShare(id int) (changeResult, error) {
	share, err := lookupShare(id)
	if err != nil {
		return changeResult{}, err
	}
	if share.IsLegacy {
		return changeResult{}, errConflict
	}
	err = share.Delete()
	return changeResult{OK: err == nil}, err
}

func listShares(_ context.Context, _ requestState, input shareListInput) (pageResult[shareSummary], error) {
	if err := input.normalize(); err != nil {
		return pageResult[shareSummary]{}, err
	}
	if _, err := lookupSubscription(input.SubscriptionID); err != nil {
		return pageResult[shareSummary]{}, err
	}
	rows := models.GetSharesBySubscriptionID(input.SubscriptionID)
	if keyword := strings.ToLower(input.Keyword); keyword != "" {
		rows = slices.DeleteFunc(rows, func(share models.SubscriptionShare) bool {
			return !strings.Contains(strings.ToLower(share.Name), keyword)
		})
	}
	slices.SortFunc(rows, func(a, b models.SubscriptionShare) int { return a.ID - b.ID })
	selected := memoryPage(input.pageInput, rows)
	rows = selected.Items
	if err := models.PopulateShareDeviceCounts(rows); err != nil {
		return pageResult[shareSummary]{}, err
	}
	items := make([]shareSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, summarizeShare(row))
	}
	return pageResult[shareSummary]{Items: items, Total: selected.Total, Page: input.Page, PageSize: input.PageSize}, nil
}

func createShare(_ context.Context, _ requestState, input shareCreateInput) (shareSummary, error) {
	if utf8.RuneCountInString(input.Name) > 100 || !input.Expiry.valid() || !validShareLimit(input.MaxDevices) {
		return shareSummary{}, errArgument
	}
	sub, err := lookupSubscription(input.SubscriptionID)
	if err != nil {
		return shareSummary{}, err
	}
	limit := sub.DefaultMaxDevices
	if input.MaxDevices != nil {
		limit = *input.MaxDevices
	}
	share := models.SubscriptionShare{
		SubscriptionID: sub.ID, Name: strings.TrimSpace(input.Name), Enabled: true, MaxDevices: limit,
		ExpireType: input.Expiry.Type, ExpireDays: input.Expiry.Days, ExpireAt: input.Expiry.At,
	}
	err = share.Add()
	return summarizeShare(share), err
}

func updateShare(_ context.Context, _ requestState, input shareUpdateInput) (shareSummary, error) {
	if (input.Name != nil && utf8.RuneCountInString(*input.Name) > 100) ||
		(input.Expiry != nil && !input.Expiry.valid()) || !validShareLimit(input.MaxDevices) {
		return shareSummary{}, errArgument
	}
	share, err := lookupShare(input.ID)
	if err != nil {
		return shareSummary{}, err
	}
	updates := map[string]any{}
	if input.Name != nil {
		updates["name"] = strings.TrimSpace(*input.Name)
	}
	if input.Enabled != nil {
		updates["enabled"] = *input.Enabled
	}
	if input.MaxDevices != nil {
		updates["max_devices"] = *input.MaxDevices
	}
	if input.Expiry != nil {
		updates["expire_type"], updates["expire_days"], updates["expire_at"] = input.Expiry.Type, input.Expiry.Days, input.Expiry.At
	}
	if len(updates) == 0 {
		return shareSummary{}, errArgument
	}
	if err := share.UpdateFields(updates); err != nil {
		return shareSummary{}, err
	}
	rows := []models.SubscriptionShare{*share}
	if err := models.PopulateShareDeviceCounts(rows); err != nil {
		return shareSummary{}, err
	}
	return summarizeShare(rows[0]), nil
}

func lookupShare(id int) (*models.SubscriptionShare, error) {
	if id <= 0 {
		return nil, errArgument
	}
	share := models.SubscriptionShare{ID: id}
	if err := share.Find(); err != nil {
		return nil, err
	}
	return &share, nil
}

func validShareLimit(limit *int) bool {
	return limit == nil || (*limit >= 0 && *limit <= 10000)
}

type shareLink struct {
	URL string `json:"url"`
}

func exportShareLink(state requestState, share models.SubscriptionShare) (shareLink, error) {
	if !share.Enabled || share.IsExpired() || share.Token == "" {
		return shareLink{}, errConflict
	}
	query := url.Values{"token": {share.Token}}
	return shareLink{URL: state.origin + "/c/?" + query.Encode()}, nil
}
