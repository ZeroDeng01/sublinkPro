package scheduler

import (
	"fmt"

	"sublink/models"
	"sublink/services/mihomo"
)

func resolveTestDialer(node models.Node, airportDialerID int) (mihomo.CheckDialer, error) {
	if node.DialerProxyMode == models.NodeDialerOff {
		return mihomo.CheckDialer{OmitEmbedded: true}, nil
	}
	id := node.DialerProxyNodeID
	if id == 0 && node.DialerProxyMode == models.NodeDialerTestOnly {
		return mihomo.CheckDialer{}, fmt.Errorf("未选择系统检测前置节点")
	}
	if id == 0 && node.DialerProxyMode == models.NodeDialerShared && node.DialerProxyName != "" {
		if front, found := models.GetNodeByName(node.DialerProxyName); found && front.ID != node.ID {
			return mihomo.CheckDialer{Name: front.EffectiveName(), Link: front.Link}, nil
		}
	}
	switch id {
	case 0:
		id = airportDialerID
		if id == 0 || id == node.ID {
			return mihomo.CheckDialer{OmitEmbedded: id != 0}, nil
		}
	case node.ID:
		return mihomo.CheckDialer{}, fmt.Errorf("节点不能将自身设为前置代理")
	}
	front, found := models.GetNodeByID(id)
	if !found || front.Link == "" || front.EffectiveName() == "" {
		return mihomo.CheckDialer{Name: fmt.Sprintf("#%d", id)}, fmt.Errorf("检测前置节点 #%d 已失效，请重新选择", id)
	}
	return mihomo.CheckDialer{Name: front.EffectiveName(), Link: front.Link}, nil
}
