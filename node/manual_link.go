package node

import (
	"encoding/json"
	"errors"
	"strings"

	"sublink/models"
	"sublink/node/protocol"
)

var ErrInvalidManualLink = errors.New("invalid node link")

// AddManualLink imports a single link using the registry and the configured
// cross-airport deduplication policy. The returned duplicate is a skipped import.
func AddManualLink(record *models.Node, link string, crossAirportDedup bool) (*models.Node, error) {
	identity, err := protocol.ExtractLinkIdentity(link)
	if err != nil {
		return nil, ErrInvalidManualLink
	}
	if strings.TrimSpace(record.Name) == "" {
		record.Name = models.GenerateUniqueNodeName(identity.Name, 0, nil)
	} else if err := models.EnsureNodeNameAvailable(record.Name, 0); err != nil {
		return nil, err
	}
	record.Link = link
	record.LinkName = identity.Name
	record.LinkAddress = identity.Address
	record.LinkHost = identity.Host
	record.LinkPort = identity.Port
	record.Protocol = protocol.GetProtocolFromLink(link)

	if proxy, err := protocol.LinkToProxy(protocol.Urls{Url: link}, protocol.OutputConfig{}); err == nil {
		record.ContentHash = protocol.GenerateProxyContentHash(proxy)
		if record.ContentHash != "" {
			var duplicate *models.Node
			if crossAirportDedup {
				duplicate, _ = models.GetNodeByContentHash(record.ContentHash)
			} else {
				duplicate, _ = models.GetNodeByContentHashAndSourceID(record.ContentHash, 0)
			}
			if duplicate != nil {
				return duplicate, nil
			}
		}
	}
	return nil, record.Add()
}

// DuplicateNodeContent reports the existing node that owns the same connection.
type DuplicateNodeContent struct {
	Node *models.Node
}

func (*DuplicateNodeContent) Error() string { return "node connection already exists" }

// PrepareManualLinkUpdate applies registry-derived metadata and checks uniqueness before saving.
func PrepareManualLinkUpdate(record *models.Node, link, name, group string) error {
	if protocol.IsWireGuardConfig(link) {
		wg, err := protocol.ParseWireGuardConfig(link)
		if err != nil {
			return ErrInvalidManualLink
		}
		link = protocol.EncodeWireGuardURL(wg)
	}
	identity, err := protocol.ExtractLinkIdentity(link)
	if err != nil {
		return ErrInvalidManualLink
	}
	if strings.TrimSpace(name) == "" {
		name = models.GenerateUniqueNodeNameWithSource(identity.Name, record.Source, record.ID, nil)
	} else if err := models.EnsureNodeNameAvailable(name, record.ID); err != nil {
		return err
	}
	if link != record.Link {
		record.ClashExtra = ""
	}
	record.Name, record.Group, record.Link = name, group, link
	record.LinkName, record.LinkAddress, record.LinkHost, record.LinkPort = identity.Name, identity.Address, identity.Host, identity.Port
	record.Protocol = protocol.GetProtocolFromLink(link)
	proxy, err := protocol.LinkToProxy(protocol.Urls{Url: link}, protocol.OutputConfig{})
	if err != nil {
		return nil
	}
	hash := protocol.GenerateProxyContentHash(proxy)
	if hash == "" || hash == record.ContentHash {
		return nil
	}
	setting, _ := models.GetSetting("cross_airport_dedup_enabled")
	var duplicate *models.Node
	if setting == "false" {
		duplicate, _ = models.GetOtherNodeByContentHashAndSourceID(hash, record.SourceID, record.ID)
	} else {
		duplicate, _ = models.GetOtherNodeByContentHash(hash, record.ID)
	}
	if duplicate != nil {
		return &DuplicateNodeContent{Node: duplicate}
	}
	record.ContentHash = hash
	return nil
}

// UpdateRawLink applies the protocol's field editor and updates derived metadata.
func UpdateRawLink(record *models.Node, fields map[string]any) error {
	data, err := json.Marshal(fields)
	if err != nil {
		return ErrInvalidManualLink
	}
	link, err := protocol.UpdateNodeLinkFields(record.Link, string(data))
	if err != nil {
		return ErrInvalidManualLink
	}
	existing, conflict, err := models.FindNodeLinkConflict(link, record.ID)
	if err != nil {
		return err
	}
	if conflict {
		return &DuplicateNodeContent{Node: &existing}
	}
	name := record.Name
	if record.ShouldSyncNameFromLink() {
		identity, err := protocol.ExtractLinkIdentity(link)
		if err != nil {
			return ErrInvalidManualLink
		}
		if identity.Name != "" {
			name = identity.Name
		}
	}
	if err := PrepareManualLinkUpdate(record, link, name, record.Group); err != nil {
		return err
	}
	return record.Update(false)
}
