package services

import (
	"sublink/models"
	"sublink/utils"
)

// PreviewSavedSubscription 预览已保存的订阅
// 使用与实际拉取完全相同的 GetSub 逻辑，确保预览结果与拉取结果一致
func PreviewSavedSubscription(subID int) (*models.PreviewResult, error) {
	sub, err := models.GetSubcriptionByID(subID)
	if err != nil {
		return nil, err
	}

	// 使用与 GetSub 完全相同的逻辑获取节点
	// GetSub 已包含：节点/分组混合排序、过滤规则、脚本执行
	if err := sub.GetSub("preview"); err != nil {
		return nil, err
	}

	// 直接构建预览结果，不再重复调用 ApplyFilters
	// 因为 GetSub 已经完成了所有过滤和脚本处理
	totalCount := len(sub.Nodes)
	filteredCount := len(sub.Nodes)

	// 计算用量信息
	upload, download, total, expire := sub.CalculateUsageInfo()

	// 构建预览节点列表
	previewNodes := make([]models.PreviewNode, 0, filteredCount)
	nodeNamePlan := models.BuildNodeNamePlan(sub.Nodes, sub.NodeNamePreprocess, sub.NodeNameRule, utils.GetProtocolFromLink)

	for idx, node := range sub.Nodes {
		// 计算预览名称
		previewName := node.EffectiveName()
		previewLink := node.Link

		if sub.NodeNameRule != "" {
			previewName = nodeNamePlan.NodeNameAt(idx, node.ID)
			previewLink = utils.RenameNodeLink(node.Link, previewName)
		}

		previewNodes = append(previewNodes, models.PreviewNode{
			Node:         node,
			OriginalName: node.LinkName,
			PreviewName:  previewName,
			PreviewLink:  previewLink,
			Protocol:     utils.GetProtocolFromLink(node.Link),
			CountryFlag:  utils.ISOToFlag(node.LinkCountry),
		})
	}

	return &models.PreviewResult{
		Nodes:         previewNodes,
		TotalCount:    totalCount,
		FilteredCount: filteredCount,
		UsageUpload:   upload,
		UsageDownload: download,
		UsageTotal:    total,
		UsageExpire:   expire,
	}, nil
}
