package services

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sublink/models"
)

type TaskTrafficFilter struct {
	Group    string
	Source   string
	Search   string
	Page     int
	PageSize int
}

type TaskTrafficResult struct {
	Nodes    []TaskNodeTraffic `json:"nodes"`
	Total    int               `json:"total"`
	Page     int               `json:"page,omitempty"`
	PageSize int               `json:"pageSize,omitempty"`
	Enabled  *bool             `json:"enabled,omitempty"`
}

type TaskNodeTraffic struct {
	NodeID     int    `json:"nodeId"`
	Name       string `json:"name"`
	OriginName string `json:"originName"`
	Group      string `json:"group"`
	Source     string `json:"source"`
	Bytes      int64  `json:"bytes"`
	Formatted  string `json:"formatted"`
}

// ReadTaskTraffic applies the same filtering and pagination to Web and MCP task results.
func ReadTaskTraffic(task models.Task, filter TaskTrafficFilter) (TaskTrafficResult, error) {
	result := TaskTrafficResult{Nodes: []TaskNodeTraffic{}}
	if task.Result == "" {
		return result, nil
	}
	var data struct {
		Traffic *struct {
			ByNode map[int]int64 `json:"byNode"`
		} `json:"traffic"`
	}
	if err := json.Unmarshal([]byte(task.Result), &data); err != nil {
		return result, err
	}
	if data.Traffic == nil {
		return result, nil
	}
	byNode := data.Traffic.ByNode
	enabled := byNode != nil
	result.Enabled = &enabled
	if len(byNode) == 0 {
		return result, nil
	}
	page, pageSize := max(1, filter.Page), filter.PageSize
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	result.Page, result.PageSize = page, pageSize
	search := strings.ToLower(filter.Search)
	// 获取所有节点ID
	nodeIDs := make([]int, 0, len(byNode))
	for id := range byNode {
		nodeIDs = append(nodeIDs, id)
	}

	// 从数据库查询节点详情
	nodes, err := models.GetNodesByIDs(nodeIDs)
	if err != nil {
		return result, err
	}

	// 构建节点ID到节点的映射
	nodeMap := make(map[int]models.Node)
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	allNodes := make([]TaskNodeTraffic, 0, len(byNode))
	for nodeID, bytes := range byNode {
		node, exists := nodeMap[nodeID]
		if !exists {
			// 节点可能已被删除
			continue
		}

		// 分组过滤
		if filter.Group != "" && node.Group != filter.Group {
			continue
		}

		// 来源过滤
		sourceDisplay := node.Source
		if sourceDisplay == "" || sourceDisplay == "manual" {
			sourceDisplay = "手动添加"
		}
		if filter.Source != "" && sourceDisplay != filter.Source && node.Source != filter.Source {
			continue
		}

		// 搜索过滤（名称或原始名称）
		if search != "" {
			nameLower := strings.ToLower(node.Name)
			originNameLower := strings.ToLower(node.LinkName)
			if !strings.Contains(nameLower, search) && !strings.Contains(originNameLower, search) {
				continue
			}
		}

		allNodes = append(allNodes, TaskNodeTraffic{
			NodeID:     nodeID,
			Name:       node.Name,
			OriginName: node.LinkName,
			Group:      node.Group,
			Source:     sourceDisplay,
			Bytes:      bytes,
			Formatted:  formatTrafficBytes(bytes),
		})
	}

	// 按流量降序排序
	sort.Slice(allNodes, func(i, j int) bool {
		if allNodes[i].Bytes == allNodes[j].Bytes {
			return allNodes[i].NodeID < allNodes[j].NodeID
		}
		return allNodes[i].Bytes > allNodes[j].Bytes
	})

	result.Total = len(allNodes)
	if page-1 < (result.Total+pageSize-1)/pageSize {
		start := (page - 1) * pageSize
		result.Nodes = allNodes[start:min(start+pageSize, result.Total)]
	}
	return result, nil
}

// formatTrafficBytes 格式化字节数
func formatTrafficBytes(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case bytes >= GB:
		return strconv.FormatFloat(float64(bytes)/float64(GB), 'f', 2, 64) + " GB"
	case bytes >= MB:
		return strconv.FormatFloat(float64(bytes)/float64(MB), 'f', 2, 64) + " MB"
	case bytes >= KB:
		return strconv.FormatFloat(float64(bytes)/float64(KB), 'f', 2, 64) + " KB"
	default:
		return strconv.FormatInt(bytes, 10) + " B"
	}
}
