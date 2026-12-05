package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"sublink/database"
	"sublink/models"
	"sublink/services/ruleproviders"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

func ruleProviderFailure(c *gin.Context, err error) {
	utils.FailWithDataI18n(c, err.Error(), nil, "ruleProviders.messages.operationFailed", map[string]any{"error": err.Error()})
}

func RuleProviderList(c *gin.Context) {
	rows, err := models.ListRuleProviders()
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, rows)
}

func RuleProviderDetail(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.FailWithI18n(c, "规则集ID无效", "ruleProviders.messages.invalidId", nil)
		return
	}
	row, err := models.GetRuleProvider(id)
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, row)
}

func RuleProviderSave(c *gin.Context) {
	var row models.RuleProvider
	if c.ContentType() == "multipart/form-data" {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, ruleproviders.MaxContentBytes+65536)
		if err := c.Request.ParseMultipartForm(ruleproviders.MaxContentBytes + 65536); err != nil {
			ruleProviderFailure(c, err)
			return
		}
		defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
		if err := json.Unmarshal([]byte(c.PostForm("metadata")), &row); err != nil {
			ruleProviderFailure(c, err)
			return
		}
		file, _, err := c.Request.FormFile("file")
		if err != nil && !errors.Is(err, http.ErrMissingFile) {
			ruleProviderFailure(c, err)
			return
		}
		if err == nil {
			defer func() { _ = file.Close() }()
			if row.Source != "manual" || row.ContentKind != "binary" {
				ruleProviderFailure(c, errors.New("文件上传仅用于手动二进制规则"))
				return
			}
			row.BinaryContent, err = io.ReadAll(io.LimitReader(file, ruleproviders.MaxContentBytes+1))
			if err != nil {
				ruleProviderFailure(c, err)
				return
			}
		}
	} else {
		// JSON控制字符最多编码成6字节；大小上限按解码后的正文计算。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, ruleproviders.MaxContentBytes*6+65536)
		if err := c.ShouldBindJSON(&row); err != nil {
			ruleProviderFailure(c, err)
			return
		}
	}
	if c.FullPath() == "/api/v1/rule-providers/add" {
		row.ID = 0
	} else if row.ID <= 0 {
		utils.FailWithI18n(c, "规则集ID无效", "ruleProviders.messages.invalidId", nil)
		return
	}
	saved, err := ruleproviders.Save(c.Request.Context(), row)
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, saved)
}

func RuleProviderDelete(c *gin.Context) {
	id, err := strconv.Atoi(c.Query("id"))
	if err != nil || id <= 0 {
		utils.FailWithI18n(c, "规则集ID无效", "ruleProviders.messages.invalidId", nil)
		return
	}
	if err = ruleproviders.Delete(id); err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.Ok(c)
}

func RuleProviderRefresh(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.FailWithI18n(c, "规则集ID无效", "ruleProviders.messages.invalidId", nil)
		return
	}
	if err = ruleproviders.Refresh(c.Request.Context(), id); err != nil {
		ruleProviderFailure(c, err)
		return
	}
	row, err := models.GetRuleProvider(id)
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, row)
}

func RuleProviderRefreshAll(c *gin.Context) {
	summary, err := ruleproviders.RefreshAll(c.Request.Context(), false)
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, summary)
}

// 客户端拉取规则文件没有后台登录态，仅此只读下载接口公开。
func RuleProviderDownload(c *gin.Context) {
	var row models.RuleProvider
	if err := database.DB.Where("name = ?", c.Param("name")).First(&row).Error; err != nil {
		c.String(http.StatusNotFound, "规则集不存在")
		return
	}
	if !row.ContentAvailable {
		c.String(http.StatusServiceUnavailable, "规则集尚未成功获取内容")
		return
	}
	// 托管内容不作为网页执行；二进制强制下载，避免同源脚本或页面被内联打开。
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	if row.ContentKind == "binary" {
		c.Header("Content-Disposition", `attachment; filename="`+row.Name+`"`)
		c.Header("Content-Type", "application/octet-stream")
		c.Header("X-Content-Type-Options", "nosniff")
		http.ServeContent(c.Writer, c.Request, row.Name, row.UpdatedAt, bytes.NewReader(row.BinaryContent))
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("X-Content-Type-Options", "nosniff")
	http.ServeContent(c.Writer, c.Request, row.Name, row.UpdatedAt, strings.NewReader(row.Content))
}

func RuleProviderProxyGet(c *gin.Context) {
	config, err := ruleproviders.GetProxyConfig()
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, config)
}

func RuleProviderProxyPut(c *gin.Context) {
	var req struct {
		// 空字符串表示直连，指针用于区分主动选择直连和漏传字段。
		Server *string `json:"server"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if err := c.ShouldBindJSON(&req); err != nil {
		ruleProviderFailure(c, err)
		return
	}
	if req.Server == nil {
		ruleProviderFailure(c, errors.New("请提供server字段，留空表示直连"))
		return
	}
	config, err := ruleproviders.SetProxyServer(*req.Server)
	if err != nil {
		ruleProviderFailure(c, err)
		return
	}
	utils.OkWithData(c, config)
}

func RuleProviderProxyTest(c *gin.Context) {
	results := ruleproviders.ProbeProxies(c.Request.Context())
	utils.OkWithData(c, gin.H{"results": results})
}
