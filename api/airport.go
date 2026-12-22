package api

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sublink/dto"
	"sublink/models"
	"sublink/node"
	"sublink/services"
	"sublink/services/scheduler"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

// validateCron 验证5字段Cron表达式

func normalizeAirportRequestHeaders(headers []dto.AirportRequestHeader) (models.AirportRequestHeaders, error) {
	normalized := make(models.AirportRequestHeaders, 0, len(headers))
	for _, header := range headers {
		key := strings.TrimSpace(header.Key)
		value := strings.TrimSpace(header.Value)

		if key == "" && value == "" {
			continue
		}
		if key == "" {
			return nil, errors.New("自定义 Header 的名称不能为空")
		}
		if strings.EqualFold(key, "User-Agent") {
			return nil, errors.New("User-Agent 请使用专用字段设置")
		}

		normalized = append(normalized, models.AirportRequestHeader{
			Key:   key,
			Value: value,
		})
	}
	return normalized, nil
}

func bindAirportNodeRetention(c *gin.Context, request *dto.AirportNodeRetentionRequest) (*models.AirportNodeRetention, bool) {
	if request == nil {
		return nil, true
	}
	policy := models.DefaultAirportNodeRetention()
	switch request.DelayMode {
	case "", models.AirportRetentionOff:
	case models.AirportRetentionPassed:
		policy.DelayMode = request.DelayMode
	case models.AirportRetentionBelow:
		if request.MaxDelayMs <= 0 {
			utils.FailWithI18n(c, "延迟阈值必须为正整数", "airports.form.retention.errors.delay", nil)
			return nil, false
		}
		policy.DelayMode, policy.MaxDelayMs = request.DelayMode, request.MaxDelayMs
	default:
		utils.FailWithI18n(c, "无效的延迟保留条件", "airports.form.retention.errors.condition", nil)
		return nil, false
	}
	switch request.SpeedMode {
	case "", models.AirportRetentionOff:
	case models.AirportRetentionPassed:
		policy.SpeedMode = request.SpeedMode
	case models.AirportRetentionAbove:
		if request.MinSpeedMBps <= 0 {
			utils.FailWithI18n(c, "下载速度阈值必须大于 0", "airports.form.retention.errors.speed", nil)
			return nil, false
		}
		policy.SpeedMode, policy.MinSpeedMBps = request.SpeedMode, request.MinSpeedMBps
	default:
		utils.FailWithI18n(c, "无效的下载速度保留条件", "airports.form.retention.errors.condition", nil)
		return nil, false
	}
	switch request.Match {
	case "", models.AirportRetentionAny:
	case models.AirportRetentionAll:
		policy.Match = request.Match
	default:
		utils.FailWithI18n(c, "无效的保留条件组合方式", "airports.form.retention.errors.condition", nil)
		return nil, false
	}
	if request.MaxAgeHours != nil {
		if *request.MaxAgeHours < 0 {
			utils.FailWithI18n(c, "有效期必须为非负整数", "airports.form.retention.errors.age", nil)
			return nil, false
		}
		policy.MaxAgeHours = *request.MaxAgeHours
	}
	return &policy, true
}

func airportWithRetentionDefaults(airport models.Airport) models.Airport {
	if airport.NodeRetention == (models.AirportNodeRetention{}) {
		airport.NodeRetention = models.DefaultAirportNodeRetention()
	}
	return airport
}

// AirportWithStats 机场数据（包含节点统计）
type AirportWithStats struct {
	models.Airport
	NodeStats models.AirportNodeStats `json:"nodeStats"`
}

// AirportList 获取机场列表（支持分页和筛选）
func AirportList(c *gin.Context) {
	// 解析分页参数
	page := 0
	pageSize := 0
	if pageStr := c.Query("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}
	if pageSizeStr := c.Query("pageSize"); pageSizeStr != "" {
		if ps, err := strconv.Atoi(pageSizeStr); err == nil && ps > 0 {
			pageSize = ps
		}
	}

	// 解析筛选参数
	filter := models.AirportFilter{
		Keyword: c.Query("keyword"),
		Group:   c.Query("group"),
	}

	// 解析启用状态筛选
	if enabledStr := c.Query("enabled"); enabledStr != "" {
		filter.Enabled = new(enabledStr == "true")
	}

	// 分页查询（带筛选）
	if page > 0 && pageSize > 0 {
		airports, total, err := new(models.Airport).ListWithFilter(page, pageSize, filter)
		if err != nil {
			utils.FailWithMsg(c, "获取机场列表失败: "+err.Error())
			return
		}

		// 填充节点数量和统计信息
		result := make([]AirportWithStats, len(airports))
		for i := range airports {
			nodes, err := models.ListNodesByAirportID(airports[i].ID)
			if err == nil {
				airports[i].NodeCount = len(nodes)
			}
			result[i] = AirportWithStats{
				Airport:   airportWithRetentionDefaults(airports[i]),
				NodeStats: models.GetAirportNodeStats(airports[i].ID),
			}
		}

		totalPages := 0
		if pageSize > 0 {
			totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
		}
		utils.OkDetailed(c, "获取成功", gin.H{
			"items":      result,
			"total":      total,
			"page":       page,
			"pageSize":   pageSize,
			"totalPages": totalPages,
		})
		return
	}

	// 不带分页，返回全部（但仍支持筛选）
	airports, _, err := new(models.Airport).ListWithFilter(0, 0, filter)
	if err != nil {
		utils.FailWithMsg(c, "获取机场列表失败: "+err.Error())
		return
	}

	// 填充节点数量和统计信息
	result := make([]AirportWithStats, len(airports))
	for i := range airports {
		nodes, err := models.ListNodesByAirportID(airports[i].ID)
		if err == nil {
			airports[i].NodeCount = len(nodes)
		}
		result[i] = AirportWithStats{
			Airport:   airportWithRetentionDefaults(airports[i]),
			NodeStats: models.GetAirportNodeStats(airports[i].ID),
		}
	}

	utils.OkDetailed(c, "获取成功", result)
}

// AirportGet 获取单个机场详情
func AirportGet(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}

	airport, err := models.GetAirportByID(id)
	if err != nil {
		utils.FailWithMsg(c, "机场不存在")
		return
	}

	// 填充节点数量
	nodes, err := models.ListNodesByAirportID(airport.ID)
	if err == nil {
		airport.NodeCount = len(nodes)
	}

	utils.OkDetailed(c, "获取成功", airportWithRetentionDefaults(*airport))
}

// AirportAdd 添加机场
func AirportAdd(c *gin.Context) {
	var req dto.AirportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误: "+err.Error())
		return
	}

	if !scheduler.ValidAirportCron(req.CronExpr) {
		utils.FailWithMsg(c, "Cron表达式格式错误")
		return
	}

	requestHeaders, err := normalizeAirportRequestHeaders(req.RequestHeaders)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	retention, valid := bindAirportNodeRetention(c, req.NodeRetention)
	if !valid {
		return
	}

	airport := models.Airport{
		Name:                         req.Name,
		URL:                          req.URL,
		CronExpr:                     req.CronExpr,
		Enabled:                      req.Enabled,
		Group:                        req.Group,
		DownloadWithProxy:            req.DownloadWithProxy,
		ProxyLink:                    req.ProxyLink,
		UserAgent:                    req.UserAgent,
		RequestHeaders:               requestHeaders,
		FetchUsageInfo:               req.FetchUsageInfo,
		SkipTLSVerify:                req.SkipTLSVerify,
		UpdateAfterDetect:            req.UpdateAfterDetect,
		UpdateAfterDetectProfileID:   req.UpdateAfterDetectProfileID,
		UpdateAfterDetectChangedOnly: req.UpdateAfterDetectChangedOnly,
		Remark:                       req.Remark,
		Logo:                         req.Logo,
		NodeNameWhitelist:            req.NodeNameWhitelist,
		NodeNameBlacklist:            req.NodeNameBlacklist,
		ProtocolWhitelist:            req.ProtocolWhitelist,
		ProtocolBlacklist:            req.ProtocolBlacklist,
		NodeNamePreprocess:           req.NodeNamePreprocess,
		DeduplicationRule:            req.DeduplicationRule,
		NodeRetention:                models.DefaultAirportNodeRetention(),
		NodeNameUniquify:             req.NodeNameUniquify,
		NodeNamePrefix:               req.NodeNamePrefix,
		NodeNameIntraUniquify:        req.NodeNameIntraUniquify,
		AutoFillCountry:              req.AutoFillCountry,
		BackfillExistingCountry:      req.BackfillExistingCountry,
	}
	if retention != nil {
		airport.NodeRetention = *retention
	}
	if req.TestDialerNodeID != nil {
		if err := models.ValidateDialerNodeID(*req.TestDialerNodeID); err != nil {
			failDialerConfig(c, err)
			return
		}
		airport.TestDialerNodeID = *req.TestDialerNodeID
	}
	if req.Priority != nil {
		airport.Priority = *req.Priority
	}

	// 检查是否重复
	if err := airport.Find(); err == nil {
		utils.FailWithMsg(c, "机场已存在（名称或URL重复）")
		return
	}

	if err := airport.Add(); err != nil {
		utils.FailWithMsg(c, "添加失败: "+err.Error())
		return
	}

	// 添加定时任务
	if req.Enabled {
		sch := scheduler.GetSchedulerManager()
		_ = sch.AddJob(airport.ID, req.CronExpr, func(id int, url string, name string) {
			scheduler.ExecuteSubscriptionTask(id, url, name)
		}, airport.ID, req.URL, req.Name)
	}

	// 立即执行一次
	if req.Enabled {
		go scheduler.ExecuteSubscriptionTaskWithTrigger(airport.ID, airport.URL, airport.Name, models.TaskTriggerManual)
	}

	utils.OkWithMsg(c, "添加成功")
}

// AirportUpdate 更新机场
func AirportUpdate(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}

	var req dto.AirportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误: "+err.Error())
		return
	}

	if !scheduler.ValidAirportCron(req.CronExpr) {
		utils.FailWithMsg(c, "Cron表达式格式错误")
		return
	}

	requestHeaders, err := normalizeAirportRequestHeaders(req.RequestHeaders)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	retention, valid := bindAirportNodeRetention(c, req.NodeRetention)
	if !valid {
		return
	}

	// 检查是否存在
	existing, err := models.GetAirportByID(id)
	if err != nil {
		utils.FailWithMsg(c, "机场不存在")
		return
	}

	conflict, err := models.HasAirportIdentityConflict(id, req.Name, req.URL)
	if err != nil {
		utils.FailWithMsg(c, "更新失败")
		return
	}
	if conflict {
		utils.FailWithMsg(c, "机场已存在（名称或URL与其他机场重复）")
		return
	}

	// 更新机场
	existing.Name = req.Name
	existing.URL = req.URL
	existing.CronExpr = req.CronExpr
	existing.Enabled = req.Enabled
	existing.Group = req.Group
	existing.DownloadWithProxy = req.DownloadWithProxy
	existing.ProxyLink = req.ProxyLink
	existing.UserAgent = req.UserAgent
	existing.RequestHeaders = requestHeaders
	existing.FetchUsageInfo = req.FetchUsageInfo
	existing.SkipTLSVerify = req.SkipTLSVerify
	existing.UpdateAfterDetect = req.UpdateAfterDetect
	existing.UpdateAfterDetectProfileID = req.UpdateAfterDetectProfileID
	existing.UpdateAfterDetectChangedOnly = req.UpdateAfterDetectChangedOnly
	existing.Remark = req.Remark
	existing.Logo = req.Logo
	existing.NodeNameWhitelist = req.NodeNameWhitelist
	existing.NodeNameBlacklist = req.NodeNameBlacklist
	existing.ProtocolWhitelist = req.ProtocolWhitelist
	existing.ProtocolBlacklist = req.ProtocolBlacklist
	existing.NodeNamePreprocess = req.NodeNamePreprocess
	existing.DeduplicationRule = req.DeduplicationRule
	existing.NodeNameUniquify = req.NodeNameUniquify
	existing.NodeNamePrefix = req.NodeNamePrefix
	existing.NodeNameIntraUniquify = req.NodeNameIntraUniquify
	existing.AutoFillCountry = req.AutoFillCountry
	existing.BackfillExistingCountry = req.BackfillExistingCountry

	if req.TestDialerNodeID != nil && *req.TestDialerNodeID != existing.TestDialerNodeID {
		if err := models.ValidateDialerNodeID(*req.TestDialerNodeID); err != nil {
			failDialerConfig(c, err)
			return
		}
	}
	if err := existing.Update(req.Priority, req.TestDialerNodeID, retention); err != nil {
		utils.FailWithMsg(c, "更新失败: "+err.Error())
		return
	}

	// 同步更新关联节点的来源名称和分组
	if err := models.UpdateNodesByAirportID(id, req.Name, req.Group); err != nil {
		// 记录错误但不阻断流程
		utils.Warn("更新关联节点失败: %v", err)
	}

	// 更新定时任务
	sch := scheduler.GetSchedulerManager()
	_ = sch.UpdateJob(id, req.CronExpr, req.Enabled, req.URL, req.Name)

	utils.OkWithMsg(c, "更新成功")
}

// AirportBatchUpdate 批量更新机场的调度和分组
func AirportBatchUpdate(c *gin.Context) {
	var req dto.AirportBatchUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误: "+err.Error())
		return
	}

	if len(req.IDs) == 0 {
		utils.FailWithMsg(c, "请选择要修改的机场")
		return
	}
	if !req.ApplyGroup && !req.ApplySchedule {
		utils.FailWithMsg(c, "请至少选择一个要修改的字段")
		return
	}
	if req.ApplySchedule {
		req.CronExpr = strings.TrimSpace(req.CronExpr)
		if req.CronExpr == "" {
			utils.FailWithMsg(c, "请输入Cron表达式")
			return
		}
		if !scheduler.ValidAirportCron(req.CronExpr) {
			utils.FailWithMsg(c, "Cron表达式格式错误")
			return
		}
	}

	updatedAirports, err := scheduler.GetSchedulerManager().BatchConfigureAirports(req.IDs, models.AirportBatchUpdateParams{
		ApplyGroup:    req.ApplyGroup,
		Group:         req.Group,
		ApplySchedule: req.ApplySchedule,
		CronExpr:      req.CronExpr,
	})
	if err != nil {
		utils.FailWithMsg(c, "批量更新失败: "+err.Error())
		return
	}

	utils.OkDetailed(c, "批量更新成功", gin.H{
		"count": len(updatedAirports),
	})
}

// AirportDelete 删除机场
func AirportDelete(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}

	// 检查是否需要同时删除关联节点
	deleteNodes := c.Query("deleteNodes") == "true"
	if deleteNodes {
		if err := models.DeleteAirportNodes(id); err != nil {
			utils.FailWithMsg(c, "删除关联节点失败")
			return
		}
	}

	airport := &models.Airport{}
	airport.ID = id
	if err := airport.Del(); err != nil {
		utils.FailWithMsg(c, "删除失败")
		return
	}

	// 删除定时任务
	sch := scheduler.GetSchedulerManager()
	sch.RemoveJob(id)

	utils.OkWithMsg(c, "删除成功")
}

// AirportPull 手动拉取机场订阅
func AirportPull(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}

	airport, err := models.GetAirportByID(id)
	if err != nil {
		utils.FailWithMsg(c, "机场不存在")
		return
	}

	_, err = scheduler.StartSubscriptionPull(*airport, func() (*models.Task, context.Context, error) {
		return services.GetTaskManager().CreateTask(models.TaskTypeSubUpdate, airport.Name, models.TaskTriggerManual, 0)
	})
	if err != nil {
		utils.FailWithMsg(c, "创建机场拉取任务失败")
		return
	}
	utils.OkWithMsg(c, "任务已提交，请稍后刷新查看结果")
}

// AirportPullAll 批量拉取机场订阅
// 支持两种模式：
// 1. 提供 ids 参数：拉取指定的机场（不论启用状态）
// 2. 不提供 ids 参数：拉取所有已启用的机场
func AirportPullAll(c *gin.Context) {
	var req dto.AirportPullAllRequest
	// 尝试解析请求体，如果没有请求体或解析失败，req.IDs 为 nil/empty
	_ = c.ShouldBindJSON(&req)

	var airportsToProcess []models.Airport

	if len(req.IDs) > 0 {
		// 模式1：拉取指定的机场（用户明确选择，不论启用状态）
		for _, id := range req.IDs {
			airport, err := models.GetAirportByID(id)
			if err != nil {
				// 跳过不存在的机场，继续处理其他机场
				utils.Warn("机场 ID %d 不存在，已跳过", id)
				continue
			}
			airportsToProcess = append(airportsToProcess, *airport)
		}
	} else {
		// 模式2：拉取所有已启用的机场
		airportModel := models.Airport{}
		allAirports, err := airportModel.List()
		if err != nil {
			utils.FailWithMsg(c, "获取机场列表失败")
			return
		}

		for _, airport := range allAirports {
			if airport.Enabled {
				airportsToProcess = append(airportsToProcess, airport)
			}
		}
	}

	if len(airportsToProcess) == 0 {
		if len(req.IDs) > 0 {
			utils.OkWithMsg(c, "没有找到有效的机场")
		} else {
			utils.OkWithMsg(c, "没有已启用的机场")
		}
		return
	}

	// 提交拉取任务
	count := 0
	for _, airport := range airportsToProcess {
		go scheduler.ExecuteSubscriptionTaskWithTrigger(airport.ID, airport.URL, airport.Name, models.TaskTriggerManual)
		count++
	}

	utils.OkWithData(c, map[string]any{
		"message": "批量拉取任务已提交",
		"count":   count,
	})
}

// AirportRefreshUsage 仅刷新机场的用量信息，不更新订阅/节点
func AirportRefreshUsage(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}

	airport, err := models.GetAirportByID(id)
	if err != nil {
		utils.FailWithMsg(c, "机场不存在")
		return
	}

	if !airport.FetchUsageInfo {
		utils.FailWithMsg(c, "该机场未开启用量信息获取")
		return
	}

	// 同步获取用量信息
	usageInfo, err := node.UpdateAirportUsageInfo(id)
	if err != nil {
		utils.FailWithMsg(c, "获取用量信息失败: "+err.Error())
		return
	}

	// 返回用量信息
	utils.OkDetailed(c, "用量信息已更新", map[string]any{
		"upload":   usageInfo.Upload,
		"download": usageInfo.Download,
		"total":    usageInfo.Total,
		"expire":   usageInfo.Expire,
	})
}
