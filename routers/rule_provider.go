package routers

import (
	"sublink/api"
	"sublink/middlewares"

	"github.com/gin-gonic/gin"
)

func RuleProviders(r *gin.Engine) {
	group := r.Group("/api/v1/rule-providers")
	group.Use(middlewares.AuthToken, middlewares.DemoModeRestrict)
	group.GET("/list", api.RuleProviderList)
	group.GET("/proxy", api.RuleProviderProxyGet)
	group.PUT("/proxy", api.RuleProviderProxyPut)
	group.POST("/proxy/test", api.RuleProviderProxyTest)
	group.GET("/:id", api.RuleProviderDetail)
	group.POST("/add", api.RuleProviderSave)
	group.POST("/update", api.RuleProviderSave)
	group.DELETE("/delete", api.RuleProviderDelete)
	group.POST("/refresh-all", api.RuleProviderRefreshAll)
	group.POST("/:id/refresh", api.RuleProviderRefresh)
	r.GET("/ruleset/:name", api.RuleProviderDownload)
	r.HEAD("/ruleset/:name", api.RuleProviderDownload)
}
