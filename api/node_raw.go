package api

import (
	"errors"
	"strconv"
	"sublink/models"
	"sublink/node"
	"sublink/node/protocol"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

// GetProtocolUIMeta 获取协议 UI 元数据（包含颜色、图标等）
// GET /api/v1/nodes/protocol-ui-meta
func GetProtocolUIMeta(c *gin.Context) {
	metas := protocol.GetAllProtocolMeta()
	utils.OkWithData(c, metas)
}

// ParseNodeLinkAPI 解析节点链接
// GET /api/v1/nodes/parse-link?link=xxx
func ParseNodeLinkAPI(c *gin.Context) {
	link := c.Query("link")
	if link == "" {
		utils.FailWithMsg(c, "链接不能为空")
		return
	}

	info, err := protocol.ParseNodeLink(link)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}

	utils.OkWithData(c, info)
}

// UpdateNodeRawRequest 更新节点原始信息请求
type UpdateNodeRawRequest struct {
	NodeID int            `json:"nodeId"` // 节点 ID
	Fields map[string]any `json:"fields"` // 要更新的字段
}

// UpdateNodeRawInfo 更新节点原始信息
// POST /api/v1/nodes/update-raw
func UpdateNodeRawInfo(c *gin.Context) {
	var req UpdateNodeRawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误")
		return
	}

	if req.NodeID <= 0 {
		utils.FailWithMsg(c, "节点ID无效")
		return
	}

	// 获取节点
	var record models.Node
	record.ID = req.NodeID
	if err := record.GetByID(); err != nil {
		utils.FailWithMsg(c, "节点不存在")
		return
	}

	if err := node.UpdateRawLink(&record, req.Fields); err != nil {
		if errors.Is(err, models.ErrNodeNameExists) {
			utils.FailWithMsg(c, "节点备注名称已存在，请换一个备注")
			return
		}
		utils.FailWithMsg(c, "更新节点原始信息失败: "+err.Error())
		return
	}

	utils.OkWithData(c, gin.H{
		"link":     record.Link,
		"linkName": record.LinkName,
	})
}

// GetNodeRawInfo 获取节点原始信息
// GET /api/v1/nodes/raw-info?id=xxx
func GetNodeRawInfo(c *gin.Context) {
	idStr := c.Query("id")
	if idStr == "" {
		utils.FailWithMsg(c, "节点ID不能为空")
		return
	}

	nodeID, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "节点ID格式错误")
		return
	}

	// 获取节点
	var node models.Node
	node.ID = nodeID
	if err := node.GetByID(); err != nil {
		utils.FailWithMsg(c, "节点不存在")
		return
	}

	// 解析链接
	info, err := protocol.ParseNodeLink(node.Link)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}

	utils.OkWithData(c, info)
}
