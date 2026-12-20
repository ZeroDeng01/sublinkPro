package api

import (
	"net/http"
	"strconv"
	"sublink/dto"
	"sublink/models"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

func SubAccessLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.FailWithCodeI18n(c, http.StatusBadRequest, "无效的订阅ID", "subscriptions.accessLogs.invalidSubscription", nil)
		return
	}
	writeAccessLogs(c, id, false)
}

// ShareLogs 获取分享的访问日志
func ShareLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Query("shareId"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "无效的分享ID"})
		return
	}
	writeAccessLogs(c, id, true)
}

func writeAccessLogs(c *gin.Context, id int, share bool) {
	c.Header("Cache-Control", "private, no-store")
	ctx := c.Request.Context()
	var data any
	var err error
	if params := c.Request.URL.Query(); params.Has("page") || params.Has("pageSize") {
		var options dto.AccessLogPageQuery
		if err := c.ShouldBindQuery(&options); err != nil {
			utils.FailWithCodeI18n(c, http.StatusBadRequest, "访问日志查询参数无效", "subscriptions.accessLogs.invalidQuery", nil)
			return
		}
		if share {
			data, err = models.GetShareAccessLogPage(ctx, id, options)
		} else {
			data, err = models.GetSubscriptionAccessLogPage(ctx, id, options)
		}
	} else if share {
		data, err = models.GetShareAccessLogs(ctx, id)
	} else {
		data, err = models.GetSubscriptionAccessLogs(ctx, id)
	}
	if err != nil {
		utils.Error("查询访问日志失败: %v", err)
		if share {
			utils.ResultI18n(c, http.StatusInternalServerError, http.StatusInternalServerError, "获取访问日志失败", nil, "subscriptions.accessLogs.loadFailed", nil)
		} else {
			utils.FailWithCodeI18n(c, http.StatusInternalServerError, "获取访问日志失败", "subscriptions.accessLogs.loadFailed", nil)
		}
		return
	}
	if share {
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": data})
	} else {
		utils.OkDetailed(c, "获取成功", data)
	}
}
