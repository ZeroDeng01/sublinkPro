package mcp

import (
	"context"
	"errors"
	"strings"

	"sublink/models"
	"sublink/node"
	"sublink/node/protocol"
)

type nodeLinkInput struct {
	Link string `json:"link"`
}

type nodeLinkUpdate struct {
	ID    int     `json:"id"`
	Name  *string `json:"name,omitempty"`
	Group *string `json:"group,omitempty"`
	Link  *string `json:"link,omitempty"`
}

type nodeRawUpdate struct {
	ID     int            `json:"id"`
	Fields map[string]any `json:"fields" jsonschema:"Protocol fields with case-sensitive names from nodes_raw_get, such as Port"`
}

type nodeCountryFill struct {
	AirportID int  `json:"airportId,omitempty"`
	OnlyEmpty bool `json:"onlyEmpty"`
}

func (s *Server) registerNodeLinks() {
	const module = "nodes"
	addSensitiveRead(s, "nodes_parse_link", "Parse a supplied node connection link into its protocol fields.", module,
		func(_ context.Context, _ requestState, input nodeLinkInput) (protocol.ParsedNodeInfo, error) {
			return parseNodeLink(input.Link)
		})
	addSensitiveRead(s, "nodes_raw_get", "Read all protocol fields of a stored node, including credentials.", module,
		func(_ context.Context, _ requestState, input nodeID) (protocol.ParsedNodeInfo, error) {
			record, err := lookupNode(input.ID)
			if err != nil {
				return protocol.ParsedNodeInfo{}, err
			}
			return parseNodeLink(record.Link)
		})
	addTool(s, "nodes_update", "Update the name, group or connection link of an existing node.", requirement{module, "write"}, toolEffects{idempotent: true}, updateNodeLink)
	addTool(s, "nodes_raw_update", "Update protocol fields without returning connection credentials.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input nodeRawUpdate) (nodeSummary, error) {
			if len(input.Fields) == 0 || len(input.Fields) > 100 {
				return nodeSummary{}, errArgument
			}
			record, err := lookupNode(input.ID)
			if err != nil {
				return nodeSummary{}, err
			}
			err = node.UpdateRawLink(&record, input.Fields)
			return summarizeNode(record), nodeLinkError(err)
		})
	addTool(s, "nodes_fill_country", "Apply saved country rules to node names, optionally limiting the operation to one airport or to empty countries.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input nodeCountryFill) (models.NodeCountryFillResult, error) {
			if input.AirportID < 0 {
				return models.NodeCountryFillResult{}, errArgument
			}
			return models.FillNodeCountries(input.AirportID, input.OnlyEmpty)
		})
}

func lookupNode(id int) (models.Node, error) {
	if id <= 0 {
		return models.Node{}, errArgument
	}
	record := models.Node{ID: id}
	err := record.GetByID()
	return record, err
}

func parseNodeLink(link string) (protocol.ParsedNodeInfo, error) {
	parsed, err := protocol.ParseNodeLink(link)
	if err != nil {
		return protocol.ParsedNodeInfo{}, errArgument
	}
	return *parsed, nil
}

func updateNodeLink(_ context.Context, _ requestState, input nodeLinkUpdate) (nodeSummary, error) {
	if input.Link == nil && input.Name == nil && input.Group == nil {
		return nodeSummary{}, errArgument
	}
	record, err := lookupNode(input.ID)
	if err != nil {
		return nodeSummary{}, err
	}
	link, name, group := record.Link, record.Name, record.Group
	if input.Link != nil {
		link = *input.Link
	}
	if input.Name != nil {
		name = *input.Name
		record.NameMode = models.NodeNameModeRemark
		if strings.TrimSpace(name) == "" {
			record.NameMode = models.NodeNameModeLink
		}
	}
	if input.Group != nil {
		group = *input.Group
	}
	if err := node.PrepareManualLinkUpdate(&record, link, name, group); err != nil {
		return nodeSummary{}, nodeLinkError(err)
	}
	err = record.Update(false)
	return summarizeNode(record), nodeLinkError(err)
}

func nodeLinkError(err error) error {
	var duplicate *node.DuplicateNodeContent
	switch {
	case errors.Is(err, node.ErrInvalidManualLink):
		return errArgument
	case errors.As(err, &duplicate), errors.Is(err, models.ErrNodeNameExists):
		return errConflict
	default:
		return err
	}
}
