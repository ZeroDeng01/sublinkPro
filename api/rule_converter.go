package api

import (
	"sublink/services"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

// ConvertRulesRequest 规则转换请求
type ConvertRulesRequest struct {
	RuleSource       string `json:"ruleSource"`       // 远程 ACL 配置 URL
	Category         string `json:"category"`         // clash / surge
	Expand           bool   `json:"expand"`           // 是否展开规则
	Template         string `json:"template"`         // 当前模板内容
	UseProxy         bool   `json:"useProxy"`         // 是否使用代理
	ProxyLink        string `json:"proxyLink"`        // 代理节点链接（可选）
	EnableIncludeAll bool   `json:"enableIncludeAll"` // 是否启用 include-all 模式
}

// ConvertRulesResponse 规则转换响应
type ConvertRulesResponse struct {
	Content string `json:"content"` // 转换后的完整模板内容
}

// ConvertRules 规则转换 API
func ConvertRules(c *gin.Context) {
	var req ConvertRulesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "参数错误: "+err.Error())
		return
	}
	content, err := services.ConvertRemoteTemplateRules(req.RuleSource, req.Category, req.Template, req.Expand, req.UseProxy, req.ProxyLink, req.EnableIncludeAll)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkDetailed(c, "ok", ConvertRulesResponse{Content: content})
}
