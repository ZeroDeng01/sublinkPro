package node

import (
	"context"
	"sublink/models"
	"sublink/node/protocol"
	"sublink/utils"
	"time"
)

type airportNodeRetentionInput struct {
	discarded    []*protocol.Proxy
	dedupRules   map[string][]string
	upstreamKeys []airportUpstreamDedupKey
	admitted     map[string][]airportAdmittedDedupNode
}

type airportUpstreamDedupKey struct {
	key  string
	name string
}

type airportAdmittedDedupNode struct {
	upstreamKey string
	savedLink   string
}

// Record the node that will actually exist after the sync, including an unchanged
// match whose incoming link could not be written due to a foreign link conflict.
func (input *airportNodeRetentionInput) recordAdmittedNode(upstreamIndex int, node *models.Node, usesUpstreamLink bool) {
	if input == nil || len(input.dedupRules[node.Protocol]) == 0 {
		return
	}
	entry := airportAdmittedDedupNode{savedLink: node.Link}
	if usesUpstreamLink {
		upstream := input.upstreamKeys[upstreamIndex]
		entry.upstreamKey = upstream.key
		if upstream.key != "" && upstream.name == node.LinkName {
			entry.savedLink = ""
		}
	}
	if input.admitted == nil {
		input.admitted = make(map[string][]airportAdmittedDedupNode)
	}
	input.admitted[node.Protocol] = append(input.admitted[node.Protocol], entry)
}

// Saved names only need a second key for protocols with eligible historical nodes.
func (input *airportNodeRetentionInput) admittedDedupKeys(ctx context.Context, protoType string, fields []string) (map[string]bool, error) {
	nodes := input.admitted[protoType]
	keys := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if node.upstreamKey != "" {
			keys[node.upstreamKey] = true
		}
		if node.savedLink != "" {
			if key := airportLinkDeduplicationKey(node.savedLink, protoType, fields); key != "" {
				keys[key] = true
			}
		}
	}
	return keys, nil
}

func airportProxyContentHash(proxy protocol.Proxy) string {
	proxy.Server = utils.WrapIPv6Host(proxy.Server)
	return protocol.GenerateProxyContentHash(proxy)
}

func reconstructAirportNodeHash(node models.Node) string {
	proxy, err := protocol.LinkToProxy(protocol.Urls{Url: node.Link, ClashExtra: node.ClashExtra}, protocol.OutputConfig{})
	if err != nil {
		return ""
	}
	return airportProxyContentHash(proxy)
}

func matchesAirportNodeRetention(policy models.AirportNodeRetention, node *models.Node, snapshotTime time.Time) bool {
	delayEnabled := policy.DelayMode == models.AirportRetentionPassed || policy.DelayMode == models.AirportRetentionBelow
	speedEnabled := policy.SpeedMode == models.AirportRetentionPassed || policy.SpeedMode == models.AirportRetentionAbove
	delayMatches := delayEnabled && node.LatencyTestPassed() &&
		(policy.DelayMode != models.AirportRetentionBelow || node.DelayTime < int(policy.MaxDelayMs)) &&
		airportCheckIsFresh(node.LatencyCheckAt, policy.MaxAgeHours, snapshotTime)
	if !speedEnabled {
		return delayMatches
	}
	if delayEnabled {
		if policy.Match == models.AirportRetentionAll && !delayMatches {
			return false
		}
		if policy.Match != models.AirportRetentionAll && delayMatches {
			return true
		}
	}
	return node.DownloadTestPassed() &&
		(policy.SpeedMode != models.AirportRetentionAbove || node.Speed > policy.MinSpeedMBps) &&
		airportCheckIsFresh(node.SpeedCheckAt, policy.MaxAgeHours, snapshotTime)
}

func airportCheckIsFresh(timestamp string, maxAgeHours int32, snapshotTime time.Time) bool {
	if maxAgeHours == 0 {
		return true
	}
	checkedAt, err := time.ParseInLocation(time.DateTime, timestamp, time.Local)
	if err != nil {
		return false
	}
	ageSeconds := snapshotTime.Unix() - checkedAt.Unix()
	return ageSeconds >= 0 && ageSeconds <= int64(maxAgeHours)*3600
}

func (input *airportNodeRetentionInput) selectNodes(ctx context.Context, airport *models.Airport, existing []models.Node, matched map[int]bool, upstream syncNodeNames, discarded map[string]bool, reconstructed map[int]string, crossDedup bool, snapshotTime time.Time) (map[int]bool, error) {
	type candidate struct {
		node              *models.Node
		reconstructedHash string
	}
	var candidates []candidate
	var identities []models.AirportNodeIdentity
	for i := range existing {
		old := &existing[i]
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if matched[old.ID] || upstream[old.ContentHash] != nil || discarded[old.ContentHash] ||
			!matchesAirportNodeRetention(airport.NodeRetention, old, snapshotTime) {
			continue
		}
		// Reuse the canonical hash reconstructed during normal matching. An all-filtered
		// subscription has no normal candidates to trigger legacy reconstruction.
		hash, checked := reconstructed[old.ID]
		if !checked {
			hash = reconstructAirportNodeHash(*old)
		}
		if (old.ContentHash == "" && hash == "") || upstream[hash] != nil || discarded[hash] {
			continue
		}
		candidates = append(candidates, candidate{node: old, reconstructedHash: hash})
		if crossDedup {
			identities = append(identities, models.AirportNodeIdentity{Link: old.Link, ContentHash: old.ContentHash})
			if hash != "" && hash != old.ContentHash {
				identities = append(identities, models.AirportNodeIdentity{Link: old.Link, ContentHash: hash})
			}
		}
	}

	var foreignLinks, foreignHashes map[string]bool
	if len(identities) > 0 {
		var err error
		foreignLinks, foreignHashes, err = models.FindAirportNodeConflicts(ctx, airport.ID, identities, true)
		if err != nil {
			return nil, err
		}
	}

	retained := make(map[int]bool, len(candidates))
	retainedHashes := make(map[string]bool, len(candidates))
	dedupKeys := make(map[string]map[string]bool)
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		old, hash := candidate.node, candidate.reconstructedHash
		if retainedHashes[old.ContentHash] || retainedHashes[hash] || foreignLinks[old.Link] || foreignHashes[old.ContentHash] || foreignHashes[hash] {
			continue
		}
		if fields := input.dedupRules[old.Protocol]; len(fields) > 0 {
			key := airportLinkDeduplicationKey(old.Link, old.Protocol, fields)
			if key != "" {
				keys := dedupKeys[old.Protocol]
				if keys == nil {
					var err error
					keys, err = input.admittedDedupKeys(ctx, old.Protocol, fields)
					if err != nil {
						return nil, err
					}
					dedupKeys[old.Protocol] = keys
				}
				if keys[key] {
					continue
				}
				keys[key] = true
			}
		}
		retained[old.ID] = true
		if old.ContentHash != "" {
			retainedHashes[old.ContentHash] = true
		}
		if hash != "" {
			retainedHashes[hash] = true
		}
	}
	return retained, nil
}
