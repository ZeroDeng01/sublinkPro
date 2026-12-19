package mcp

import (
	"context"
	"errors"
	"slices"
	"strings"

	"sublink/models"
	"sublink/node"
	"sublink/node/protocol"

	"gorm.io/gorm"
)

type nodeListInput struct {
	pageInput
	Search          string                    `json:"search,omitempty" jsonschema:"Search effective node names and remarks"`
	Group           string                    `json:"group,omitempty"`
	Source          string                    `json:"source,omitempty"`
	Protocol        string                    `json:"protocol,omitempty"`
	Countries       []string                  `json:"countries,omitempty"`
	Tags            []string                  `json:"tags,omitempty"`
	MaxDelay        int                       `json:"maxDelay,omitempty"`
	MinSpeed        float64                   `json:"minSpeed,omitempty"`
	SpeedStatus     string                    `json:"speedStatus,omitempty"`
	DelayStatus     string                    `json:"delayStatus,omitempty"`
	SortBy          string                    `json:"sortBy,omitempty" jsonschema:"One of delay, speed, name, protocol, group, source, country"`
	SortOrder       string                    `json:"sortOrder,omitempty" jsonschema:"Either asc or desc"`
	MaxFraudScore   int                       `json:"maxFraudScore,omitempty"`
	ResidentialType string                    `json:"residentialType,omitempty"`
	IPType          string                    `json:"ipType,omitempty"`
	QualityStatus   string                    `json:"qualityStatus,omitempty"`
	UnlockRules     []models.UnlockFilterRule `json:"unlockRules,omitempty"`
	UnlockRuleMode  string                    `json:"unlockRuleMode,omitempty"`
	ExcludeIDs      []int                     `json:"excludeIds,omitempty"`
}

type nodeSummary struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Protocol    string  `json:"protocol"`
	Group       string  `json:"group"`
	Source      string  `json:"source"`
	Country     string  `json:"country"`
	Speed       float64 `json:"speed"`
	Delay       int     `json:"delay"`
	SpeedStatus string  `json:"speedStatus"`
	DelayStatus string  `json:"delayStatus"`
}

func summarizeNode(node models.Node) nodeSummary {
	return nodeSummary{
		ID: node.ID, Name: node.EffectiveName(), Protocol: node.Protocol, Group: node.Group,
		Source: node.Source, Country: node.LinkCountry, Speed: node.Speed, Delay: node.DelayTime,
		SpeedStatus: node.SpeedStatus, DelayStatus: node.DelayStatus,
	}
}

type nodeID struct {
	ID int `json:"id" jsonschema:"The positive ID of an existing node"`
}

type nodeLinkResult struct {
	Link string `json:"link"`
}

func (s *Server) registerNodes() {
	addRead(s, "nodes_list", "List paginated node summaries with filters and sorting.", "nodes", listNodes)
	addRead(s, "nodes_get", "Read a node summary by its ID.", "nodes", func(_ context.Context, _ requestState, input nodeID) (nodeSummary, error) {
		if input.ID <= 0 {
			return nodeSummary{}, errArgument
		}
		node := models.Node{ID: input.ID}
		err := node.GetByID()
		return summarizeNode(node), err
	})
	addSensitiveRead(s, "nodes_export_link", "Export the private connection link for an existing node.", "nodes",
		func(_ context.Context, _ requestState, input nodeID) (nodeLinkResult, error) {
			if input.ID <= 0 {
				return nodeLinkResult{}, errArgument
			}
			node := models.Node{ID: input.ID}
			err := node.GetByID()
			return nodeLinkResult{Link: node.Link}, err
		})
}

func listNodes(_ context.Context, _ requestState, input nodeListInput) (pageResult[nodeSummary], error) {
	var result pageResult[nodeSummary]
	if err := input.normalize(); err != nil {
		return result, err
	}
	if !slices.Contains([]string{"", "delay", "speed", "name", "protocol", "group", "source", "country"}, input.SortBy) ||
		!slices.Contains([]string{"", "asc", "desc"}, input.SortOrder) ||
		input.MaxDelay < 0 || input.MinSpeed < 0 || input.MaxFraudScore < 0 || input.MaxFraudScore > 100 {
		return result, errArgument
	}
	var node models.Node
	nodes, count, err := node.ListWithFiltersPaginated(models.NodeFilter{
		Search: input.Search, SearchNamesOnly: true, Group: input.Group, Source: input.Source,
		Protocol: input.Protocol, Countries: input.Countries, Tags: input.Tags,
		MaxDelay: input.MaxDelay, MinSpeed: input.MinSpeed, SpeedStatus: input.SpeedStatus, DelayStatus: input.DelayStatus,
		SortBy: input.SortBy, SortOrder: input.SortOrder, MaxFraudScore: input.MaxFraudScore,
		ResidentialType: input.ResidentialType, IPType: input.IPType, QualityStatus: input.QualityStatus,
		UnlockRules: models.NormalizeUnlockFilterRules(input.UnlockRules), UnlockRuleMode: input.UnlockRuleMode, ExcludeIDs: input.ExcludeIDs,
	}, input.Page, input.PageSize)
	if err != nil {
		return result, err
	}
	items := make([]nodeSummary, 0, len(nodes))
	for _, node := range nodes {
		items = append(items, summarizeNode(node))
	}
	return pageResult[nodeSummary]{Items: items, Total: count, Page: input.Page, PageSize: input.PageSize}, nil
}

type nodeIDs struct {
	IDs []int `json:"ids" jsonschema:"Stable node IDs, up to 100 per operation"`
}

func validIDs(ids []int) bool {
	return len(ids) > 0 && len(ids) <= 100 && !slices.ContainsFunc(ids, func(id int) bool { return id <= 0 })
}

type groupUpdate struct {
	nodeIDs
	Group string `json:"group" jsonschema:"Target group; empty clears the group"`
}

type sourceUpdate struct {
	nodeIDs
	Source string `json:"source"`
}

type countryUpdate struct {
	nodeIDs
	Country string `json:"country" jsonschema:"Two-letter country code; empty clears the country"`
}

type dialerUpdate struct {
	nodeIDs
	Mode   *string `json:"dialerProxyMode,omitempty"`
	NodeID *int    `json:"dialerProxyNodeId,omitempty"`
	Name   *string `json:"dialerProxyName,omitempty"`
}

func (s *Server) registerNodeWrites() {
	const module = "nodes"
	addTool(s, "nodes_import", "Import one supported node URL and report duplicates.", requirement{module, "write"}, toolEffects{}, importNode)
	addTool(s, "nodes_update_group", "Move nodes to a group by stable ID.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input groupUpdate) (nodeIDs, error) {
			if !validIDs(input.IDs) || len(input.Group) > 191 {
				return nodeIDs{}, errArgument
			}
			return input.nodeIDs, models.BatchUpdateGroup(input.IDs, input.Group)
		})
	addTool(s, "nodes_update_source", "Update source names for nodes by stable ID.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input sourceUpdate) (nodeIDs, error) {
			if !validIDs(input.IDs) || len(input.Source) > 191 {
				return nodeIDs{}, errArgument
			}
			return input.nodeIDs, models.BatchUpdateSource(input.IDs, input.Source)
		})
	addTool(s, "nodes_update_country", "Set or clear node country codes by stable ID.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input countryUpdate) (nodeIDs, error) {
			country := strings.ToUpper(strings.TrimSpace(input.Country))
			if !validIDs(input.IDs) || (country != "" && (len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z')) {
				return nodeIDs{}, errArgument
			}
			return input.nodeIDs, models.BatchUpdateCountry(input.IDs, country)
		})
	addTool(s, "nodes_update_dialer", "Set or clear the front proxy used by selected nodes.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input dialerUpdate) (nodeIDs, error) {
			update := models.NodeDialerUpdate{Mode: input.Mode, NodeID: input.NodeID, Name: input.Name}
			if !validIDs(input.IDs) || !update.Present() {
				return nodeIDs{}, errArgument
			}
			err := models.BatchUpdateDialerProxy(input.IDs, update)
			if errors.Is(err, models.ErrDialerNeedsNode) || errors.Is(err, models.ErrDialerSelf) ||
				errors.Is(err, models.ErrDialerNodeUnavailable) || errors.Is(err, models.ErrDialerInvalidMode) {
				return nodeIDs{}, errArgument
			}
			return input.nodeIDs, err
		})
	addTool(s, "nodes_delete", "Delete nodes and remove their direct subscription references.", requirement{module, "write"},
		toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input nodeIDs) (nodeIDs, error) {
			if !validIDs(input.IDs) {
				return nodeIDs{}, errArgument
			}
			return input, models.BatchDel(input.IDs)
		})
}

type nodeImportInput struct {
	Link  string `json:"link" jsonschema:"A supported single node connection URL"`
	Name  string `json:"name,omitempty"`
	Group string `json:"group,omitempty"`
}

type nodeImportResult struct {
	Node    nodeSummary `json:"node"`
	Skipped bool        `json:"skipped"`
}

func importNode(_ context.Context, _ requestState, input nodeImportInput) (nodeImportResult, error) {
	link := strings.TrimSpace(input.Link)
	if !strings.Contains(link, "://") || len(link) > 65536 || strings.ContainsAny(link, "\r\n") ||
		len(input.Group) > 191 || len(input.Name) > 191 {
		return nodeImportResult{}, errArgument
	}
	// Parse through the same registry used for Web imports, before storing the URL.
	if _, err := protocol.LinkToProxy(protocol.Urls{Url: link}, protocol.OutputConfig{}); err != nil {
		return nodeImportResult{}, errArgument
	}
	dedup, err := models.GetSettings([]string{models.CrossAirportDedupSetting})
	if err != nil {
		return nodeImportResult{}, err
	}
	record := models.Node{Name: input.Name, Group: input.Group, NameMode: models.NodeNameModeLink}
	duplicate, err := node.AddManualLink(&record, link, dedup[models.CrossAirportDedupSetting] != "false")
	switch {
	case errors.Is(err, models.ErrNodeNameExists), errors.Is(err, gorm.ErrDuplicatedKey):
		return nodeImportResult{}, errConflict
	case errors.Is(err, node.ErrInvalidManualLink):
		return nodeImportResult{}, errArgument
	case err != nil:
		return nodeImportResult{}, err
	case duplicate != nil:
		return nodeImportResult{Node: summarizeNode(*duplicate), Skipped: true}, nil
	default:
		return nodeImportResult{Node: summarizeNode(record)}, nil
	}
}
