package mcp

import (
	"context"
	"net/netip"

	"sublink/models"
	"sublink/node/protocol"
)

type nodeCatalog struct {
	Groups    []string `json:"groups"`
	Sources   []string `json:"sources"`
	Countries []string `json:"countries"`
	Protocols []string `json:"protocols"`
}

type protocolCatalog struct {
	Items []protocol.ProtocolMeta `json:"items"`
}

type nodeFields struct {
	Fields     []models.NodeFieldMeta          `json:"fields"`
	Conditions []models.NodeConditionFieldMeta `json:"conditionFields"`
}

type nodeIDPage struct {
	Items    []int `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

type ipInput struct {
	IP string `json:"ip"`
}

type ipCacheCount struct {
	Count int64 `json:"count"`
}

func (s *Server) registerNodeCatalog() {
	const module = "nodes"
	addRead(s, "nodes_catalog", "List node groups, sources, countries and protocols for filtering.", module,
		func(context.Context, requestState, noArguments) (nodeCatalog, error) {
			var node models.Node
			groups, err := node.GetAllGroups()
			if err != nil {
				return nodeCatalog{}, err
			}
			sources, err := node.GetAllSources()
			return nodeCatalog{groups, sources, models.GetAllCountries(), models.GetAllProtocols()}, err
		})
	addRead(s, "nodes_protocol_metadata", "Read the registered protocols and their fields.", module,
		func(context.Context, requestState, noArguments) (protocolCatalog, error) {
			return protocolCatalog{Items: protocol.GetAllProtocolMeta()}, nil
		})
	addRead(s, "subscriptions_protocol_metadata", "Read protocol metadata used in subscription configuration.", "subscriptions",
		func(context.Context, requestState, noArguments) (protocolCatalog, error) {
			return protocolCatalog{Items: protocol.GetAllProtocolMeta()}, nil
		})
	addRead(s, "subscriptions_node_fields", "Read node and condition fields available in subscription configuration.", "subscriptions",
		func(context.Context, requestState, noArguments) (nodeFields, error) {
			return nodeFields{models.GetNodeFieldsMeta(), models.GetNodeConditionFields()}, nil
		})
	addRead(s, "nodes_ids", "Get a page of node IDs matching the node filters.", module,
		func(ctx context.Context, state requestState, input nodeListInput) (nodeIDPage, error) {
			page, err := listNodes(ctx, state, input)
			ids := make([]int, 0, len(page.Items))
			for _, node := range page.Items {
				ids = append(ids, node.ID)
			}
			return nodeIDPage{ids, page.Total, page.Page, page.PageSize}, err
		})
	addRead(s, "nodes_select_by_ids", "Read redacted node selection details for up to 100 IDs, in the given order.", module,
		selectNodesByIDs)
	addRead(s, "nodes_ip_cache_stats", "Get the number of cached IP lookups.", module,
		func(context.Context, requestState, noArguments) (ipCacheCount, error) {
			return ipCacheCount{Count: models.GetIPInfoCount()}, nil
		})
	addTool(s, "nodes_clear_ip_cache", "Clear cached IP lookup results.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			err := models.ClearAllIPInfo()
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "nodes_lookup_ip", "Query geographic information for a public IP using the configured IP lookup service.", requirement{module, "read"}, toolEffects{idempotent: true, openWorld: true},
		func(_ context.Context, _ requestState, input ipInput) (models.IPInfo, error) {
			addr, err := netip.ParseAddr(input.IP)
			addr = addr.Unmap()
			if err != nil || !addr.IsGlobalUnicast() || addr.IsPrivate() {
				return models.IPInfo{}, errArgument
			}
			info, err := models.GetIPInfo(addr.String())
			if err != nil {
				return models.IPInfo{}, err
			}
			return *info, nil
		})
}

type nodeSelection struct {
	Items []nodeSummary `json:"items"`
}

func selectNodesByIDs(_ context.Context, _ requestState, input nodeIDs) (nodeSelection, error) {
	if !validIDs(input.IDs) {
		return nodeSelection{}, errArgument
	}
	nodes, err := models.GetNodesByIDs(input.IDs)
	if err != nil {
		return nodeSelection{}, err
	}
	index := make(map[int]nodeSummary, len(nodes))
	for _, node := range nodes {
		index[node.ID] = summarizeNode(node)
	}
	items := make([]nodeSummary, 0, len(nodes))
	for _, id := range input.IDs {
		if item, ok := index[id]; ok {
			items = append(items, item)
		}
	}
	return nodeSelection{Items: items}, nil
}
