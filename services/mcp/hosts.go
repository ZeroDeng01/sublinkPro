package mcp

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"sublink/models"
	"sublink/services/mihomo"
)

type resourceID struct {
	ID int `json:"id"`
}

type changeResult struct {
	OK bool `json:"ok"`
}

type hostInput struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	Remark   string `json:"remark,omitempty"`
}

func (input hostInput) valid() bool {
	return net.ParseIP(input.IP) != nil && len(input.Hostname) <= 255 &&
		dnsName.MatchString(strings.TrimPrefix(input.Hostname, "*.")) && len(input.Remark) <= 255
}

type hostUpdateInput struct {
	resourceID
	hostInput
}

type hostPinInput struct {
	resourceID
	Pinned bool `json:"pinned"`
}

type resourceIDs struct {
	IDs []int `json:"ids"`
}

type textResult struct {
	Text string `json:"text"`
}

type hostSyncInput struct {
	Hosts          []hostInput `json:"hosts"`
	ConfirmReplace bool        `json:"confirmReplace" jsonschema:"Confirm removal of mappings absent from the submitted list"`
}

type syncCounts struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Deleted int `json:"deleted"`
}

type hostSettings struct {
	PersistHost      bool   `json:"persistHost"`
	DNSServer        string `json:"dnsServer"`
	DNSUseProxy      bool   `json:"dnsUseProxy"`
	DNSProxyStrategy string `json:"dnsProxyStrategy"`
	DNSProxyNodeID   int    `json:"dnsProxyNodeId"`
	ExpireHours      int    `json:"expireHours"`
}

func (s *Server) registerHosts() {
	const module = "hosts"
	addRead(s, "hosts_list", "List DNS host overrides.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[models.Host], error) {
			if err := input.normalize(); err != nil {
				return pageResult[models.Host]{}, err
			}
			items, err := (&models.Host{}).List()
			return memoryPage(input, items), err
		})
	addRead(s, "hosts_export", "Export the Host mappings in the application's text format.", module,
		func(context.Context, requestState, noArguments) (textResult, error) {
			return textResult{Text: models.ExportHostsToText()}, nil
		})
	addTool(s, "hosts_create", "Create a manual Host override.", requirement{module, "write"}, toolEffects{},
		func(_ context.Context, _ requestState, input hostInput) (models.Host, error) {
			if !input.valid() {
				return models.Host{}, errArgument
			}
			host := models.Host{Hostname: input.Hostname, IP: input.IP, Remark: input.Remark}
			err := host.Add()
			return host, err
		})
	addTool(s, "hosts_update", "Replace an existing Host override's name, IP and remark.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input hostUpdateInput) (models.Host, error) {
			if input.ID <= 0 || !input.valid() {
				return models.Host{}, errArgument
			}
			host, err := models.GetHostByID(input.ID)
			if err != nil {
				return models.Host{}, err
			}
			host.Hostname, host.IP, host.Remark = input.Hostname, input.IP, input.Remark
			if err := host.Update(); err != nil {
				return models.Host{}, err
			}
			updated, err := models.GetHostByID(input.ID)
			if err != nil {
				return models.Host{}, err
			}
			return *updated, nil
		})
	addTool(s, "hosts_delete", "Delete up to 100 Host overrides by ID.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceIDs) (changeResult, error) {
			if !validIDs(input.IDs) {
				return changeResult{}, errArgument
			}
			err := models.BatchDeleteHosts(input.IDs)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "hosts_set_pinned", "Pin or unpin a Host override.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input hostPinInput) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			err := models.SetHostPinned(input.ID, input.Pinned)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "hosts_sync", "Replace all Host overrides with validated mappings.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input hostSyncInput) (syncCounts, error) {
			if !input.ConfirmReplace || len(input.Hosts) > 1000 {
				return syncCounts{}, errArgument
			}
			seen := make(map[string]bool, len(input.Hosts))
			var text strings.Builder
			for _, host := range input.Hosts {
				name := strings.ToLower(host.Hostname)
				if !host.valid() || seen[name] || strings.ContainsAny(host.Remark, "\r\n") {
					return syncCounts{}, errArgument
				}
				seen[name] = true
				fmt.Fprintf(&text, "%s %s # %s\n", name, host.IP, host.Remark)
			}
			added, updated, deleted, err := models.SyncHostsFromText(text.String())
			return syncCounts{added, updated, deleted}, err
		})

	addRead(s, "hosts_settings_get", "Read Host persistence, expiration and DNS configuration.", module,
		func(context.Context, requestState, noArguments) (hostSettings, error) {
			values, err := models.GetSettings([]string{"speed_test_persist_host", "dns_server", "dns_use_proxy", "dns_proxy_strategy", "dns_proxy_node_id"})
			strategy := values["dns_proxy_strategy"]
			if strategy == "" {
				strategy = "auto"
			}
			nodeID, _ := strconv.Atoi(values["dns_proxy_node_id"])
			return hostSettings{
				PersistHost: values["speed_test_persist_host"] == "true", DNSServer: values["dns_server"],
				DNSUseProxy: values["dns_use_proxy"] == "true", DNSProxyStrategy: strategy,
				DNSProxyNodeID: nodeID, ExpireHours: models.GetHostExpireHours(),
			}, err
		})
	addRead(s, "hosts_dns_presets", "List the available DNS presets.", module,
		func(context.Context, requestState, noArguments) (dnsPresets, error) {
			return dnsPresets{Items: mihomo.GetDNSPresets()}, nil
		})
	addTool(s, "hosts_settings_update", "Save the Host persistence and DNS configuration. An empty DNS server uses system DNS.", requirement{module, "write"}, toolEffects{idempotent: true, openWorld: true},
		updateHostSettings)
}

type dnsPresets struct {
	Items []map[string]string `json:"items"`
}

func updateHostSettings(_ context.Context, _ requestState, input hostSettings) (changeResult, error) {
	if len(input.DNSServer) > 2048 || input.ExpireHours < 0 || input.ExpireHours > 24*365 ||
		(input.DNSProxyStrategy != "auto" && input.DNSProxyStrategy != "manual") ||
		input.DNSProxyNodeID < 0 || (input.DNSProxyStrategy == "manual" && input.DNSProxyNodeID == 0) {
		return changeResult{}, errArgument
	}
	if input.DNSProxyNodeID > 0 {
		if err := (&models.Node{ID: input.DNSProxyNodeID}).GetByID(); err != nil {
			return changeResult{}, err
		}
	}
	err := models.SetSettings([]models.SystemSetting{
		{Key: "speed_test_persist_host", Value: strconv.FormatBool(input.PersistHost)},
		{Key: "dns_server", Value: input.DNSServer},
		{Key: "dns_use_proxy", Value: strconv.FormatBool(input.DNSUseProxy)},
		{Key: "dns_proxy_strategy", Value: input.DNSProxyStrategy},
		{Key: "dns_proxy_node_id", Value: strconv.Itoa(input.DNSProxyNodeID)},
		{Key: "host_expire_hours", Value: strconv.Itoa(input.ExpireHours)},
	})
	return changeResult{OK: err == nil}, err
}
