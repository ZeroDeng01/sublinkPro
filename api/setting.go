package api

import (
	"sublink/models"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

// GetBaseTemplates 获取基础模板配置
func GetBaseTemplates(c *gin.Context) {
	clashTemplate, _ := models.GetSetting("base_template_clash")
	surgeTemplate, _ := models.GetSetting("base_template_surge")

	utils.OkDetailed(c, "获取成功", gin.H{
		"clashTemplate": clashTemplate,
		"surgeTemplate": surgeTemplate,
	})
}

// UpdateBaseTemplate 更新基础模板配置
func UpdateBaseTemplate(c *gin.Context) {
	var req struct {
		Category string `json:"category" binding:"required,oneof=clash surge"`
		Content  string `json:"content"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误：category 必须为 clash 或 surge")
		return
	}

	key := "base_template_" + req.Category
	if err := models.SetSetting(key, req.Content); err != nil {
		utils.FailWithMsg(c, "保存模板失败: "+err.Error())
		return
	}

	categoryName := "Clash"
	if req.Category == "surge" {
		categoryName = "Surge"
	}
	utils.OkWithMsg(c, categoryName+" 基础模板保存成功")
}

// GetSystemDomain 获取系统域名配置
func GetSystemDomain(c *gin.Context) {
	domain, _ := models.GetSetting(models.SystemDomainSetting)
	utils.OkWithData(c, gin.H{"systemDomain": domain})
}

// UpdateSystemDomain 更新系统域名配置
func UpdateSystemDomain(c *gin.Context) {
	var req struct {
		SystemDomain string `json:"systemDomain"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}
	if err := models.SetSetting(models.SystemDomainSetting, req.SystemDomain); err != nil {
		utils.FailWithMsg(c, "保存失败: "+err.Error())
		return
	}
	utils.OkWithMsg(c, "保存成功")
}

// GetNodeDedupConfig 获取节点去重配置
func GetNodeDedupConfig(c *gin.Context) {
	crossAirportDedup, _ := models.GetSetting(models.CrossAirportDedupSetting)
	utils.OkDetailed(c, "获取成功", gin.H{
		"crossAirportDedupEnabled": crossAirportDedup != "false",
	})
}

// UpdateNodeDedupConfig 更新节点去重配置
func UpdateNodeDedupConfig(c *gin.Context) {
	var req struct {
		CrossAirportDedupEnabled *bool `json:"crossAirportDedupEnabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}
	if req.CrossAirportDedupEnabled == nil {
		utils.FailWithMsg(c, "缺少必填字段 crossAirportDedupEnabled")
		return
	}

	if err := models.SetCrossAirportDedup(*req.CrossAirportDedupEnabled); err != nil {
		utils.FailWithMsg(c, "保存失败: "+err.Error())
		return
	}
	utils.OkWithMsg(c, "保存成功")
}

// GetGlobalNodeProcessingConfig 获取全局节点处理配置
func GetGlobalNodeProcessingConfig(c *gin.Context) {
	settings, err := models.GetGlobalNodeProcessing()
	if err != nil {
		utils.FailWithMsg(c, "读取全局节点处理配置失败")
		return
	}
	utils.OkDetailed(c, "获取成功", settings)
}

// UpdateGlobalNodeProcessingConfig 更新全局节点处理配置
func UpdateGlobalNodeProcessingConfig(c *gin.Context) {
	var req models.GlobalNodeProcessing
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误")
		return
	}
	if err := req.Save(); err != nil {
		utils.FailWithMsg(c, "保存全局节点处理配置失败: "+err.Error())
		return
	}
	utils.OkWithMsg(c, "保存成功")
}
