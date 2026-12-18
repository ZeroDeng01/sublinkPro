package models

import (
	"errors"
	"fmt"
	"strings"

	"sublink/database"

	"gorm.io/gorm"
)

var (
	ErrDialerNodeUnavailable = errors.New("前置代理节点不存在或没有有效链接")
	ErrDialerSelf            = errors.New("节点不能将自身设为前置代理")
	ErrDialerNeedsNode       = errors.New("仅系统检测时请选择实际的前置代理节点")
	ErrDialerInvalidMode     = errors.New("无效的前置代理用途")
)

const (
	NodeDialerInherit  = "inherit"
	NodeDialerShared   = "shared"
	NodeDialerGroup    = "group"
	NodeDialerTestOnly = "test_only"
	NodeDialerOff      = "off"
)

func defaultNodeDialerMode(name string, id int) string {
	if id != 0 || strings.TrimSpace(name) != "" {
		return NodeDialerShared
	}
	return NodeDialerInherit
}

// NodeDialerUpdate distinguishes omitted settings from an explicit clear.
type NodeDialerUpdate struct {
	Mode   *string `json:"dialerProxyMode"`
	NodeID *int    `json:"dialerProxyNodeId"`
	Name   *string `json:"dialerProxyName"`
}

func (u NodeDialerUpdate) Present() bool {
	return u.Mode != nil || u.NodeID != nil || u.Name != nil
}

func ValidateDialerNodeID(id int) error {
	if id == 0 {
		return nil
	}
	_, err := findDialerNode(id)
	return err
}

func findDialerNode(id int) (*Node, error) {
	node, ok := GetNodeByID(id)
	if !ok || strings.TrimSpace(node.Link) == "" {
		return nil, fmt.Errorf("%w (#%d)", ErrDialerNodeUnavailable, id)
	}
	return node, nil
}

func (u NodeDialerUpdate) Apply(node *Node) error {
	if !u.Present() {
		return nil
	}
	mode, id, name := node.DialerProxyMode, node.DialerProxyNodeID, node.DialerProxyName
	if u.Mode != nil {
		mode = *u.Mode
	}
	if u.Name != nil {
		name = strings.TrimSpace(*u.Name)
		if u.NodeID == nil {
			id = 0
		}
	}
	if u.NodeID != nil {
		id = *u.NodeID
	}
	if u.Mode == nil && u.Name != nil && id == 0 && name == "" && (mode == NodeDialerGroup || mode == NodeDialerTestOnly) {
		mode = NodeDialerInherit
	}
	if mode == "" || (u.Mode == nil && (mode == NodeDialerInherit || mode == NodeDialerOff) && (id != 0 || name != "")) {
		mode = defaultNodeDialerMode(name, id)
	}
	switch mode {
	case NodeDialerInherit, NodeDialerOff:
		id, name = 0, ""
	case NodeDialerTestOnly:
		// Older clients can still change a front proxy by name without making it public.
		if id == 0 && u.NodeID == nil && node.DialerProxyMode != NodeDialerGroup && name != "" {
			if front, ok := GetNodeByName(name); ok {
				id = front.ID
			}
		}
		if id == 0 {
			return ErrDialerNeedsNode
		}
		name = ""
	case NodeDialerShared:
		mode = defaultNodeDialerMode(name, id)
	case NodeDialerGroup:
		// A named subscription group is never a server-side dialer.
		id = 0
	default:
		return ErrDialerInvalidMode
	}
	if id != 0 {
		if id == node.ID {
			return ErrDialerSelf
		}
		front, err := findDialerNode(id)
		if err != nil {
			return err
		}
		if mode != NodeDialerTestOnly {
			name = front.EffectiveName()
		}
	}
	node.DialerProxyMode, node.DialerProxyNodeID, node.DialerProxyName = mode, id, name
	return nil
}

func (node Node) SubscriptionDialerName() string {
	switch node.DialerProxyMode {
	case NodeDialerTestOnly, NodeDialerOff, NodeDialerInherit:
		return ""
	default:
		return node.DialerProxyName
	}
}

func (node Node) OmitsSubscriptionDialer() bool {
	return node.DialerProxyMode == NodeDialerTestOnly || node.DialerProxyMode == NodeDialerOff
}

// PrepareSubscriptionDialers refreshes public names and removes internal references from subscription copies.
func PrepareSubscriptionDialers(nodes []Node) {
	for i := range nodes {
		node := &nodes[i]
		node.DialerProxyName = node.SubscriptionDialerName()
		if node.DialerProxyMode == NodeDialerTestOnly {
			node.DialerProxyNodeID = 0
		} else if node.DialerProxyNodeID > 0 {
			node.DialerProxyName = ""
			if front, ok := GetNodeByID(node.DialerProxyNodeID); ok {
				node.DialerProxyName = front.EffectiveName()
			}
		}
	}
}

// BatchUpdateDialerProxy validates the entire selection before committing any of it.
func BatchUpdateDialerProxy(ids []int, update NodeDialerUpdate) error {
	if len(ids) == 0 || !update.Present() {
		return nil
	}
	var nodes []Node
	err := database.WithTransaction(func(tx *gorm.DB) error {
		if err := tx.Select("id", "dialer_proxy_mode", "dialer_proxy_node_id", "dialer_proxy_name").Where("id IN ?", ids).Find(&nodes).Error; err != nil {
			return err
		}
		for i := range nodes {
			if err := update.Apply(&nodes[i]); err != nil {
				return err
			}
		}
		type dialerSettings struct {
			mode, name string
			id         int
		}
		bySettings := make(map[dialerSettings][]int)
		for _, node := range nodes {
			settings := dialerSettings{node.DialerProxyMode, node.DialerProxyName, node.DialerProxyNodeID}
			bySettings[settings] = append(bySettings[settings], node.ID)
		}
		for settings, batch := range bySettings {
			if err := tx.Model(&Node{}).Where("id IN ?", batch).Updates(map[string]any{
				"dialer_proxy_mode": settings.mode, "dialer_proxy_name": settings.name, "dialer_proxy_node_id": settings.id,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, updated := range nodes {
		if cached, ok := nodeCache.Get(updated.ID); ok {
			cached.DialerProxyMode = updated.DialerProxyMode
			cached.DialerProxyNodeID = updated.DialerProxyNodeID
			cached.DialerProxyName = updated.DialerProxyName
			nodeCache.Set(updated.ID, cached)
		}
	}
	return nil
}
