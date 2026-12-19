package routers

import (
	"strings"

	"sublink/api"
	"sublink/middlewares"

	"github.com/gin-gonic/gin"
)

func MCP(r *gin.Engine, version string) {
	handlers := api.NewMCP(version)
	r.POST("/api/mcp", handlers.Protocol)
	r.GET("/api/mcp", handlers.Protocol)
	r.DELETE("/api/mcp", handlers.Protocol)
	r.GET("/.well-known/oauth-protected-resource/api/mcp", handlers.Metadata)
	r.GET("/.well-known/oauth-authorization-server", handlers.Metadata)
	r.GET("/api/mcp/oauth/authorize", handlers.Authorize)
	r.POST("/api/mcp/oauth/token", handlers.Token)
	r.POST("/api/mcp/oauth/revoke", handlers.Revoke)

	management := r.Group("/api/v1/mcp", api.MCPAdmin)
	management.GET("/settings", handlers.GetSettings)
	management.PUT("/settings", middlewares.DemoModeRestrict, handlers.PutSettings)
	management.GET("/keys", middlewares.DemoModeRestrict, handlers.ListKeys)
	management.POST("/keys", middlewares.DemoModeRestrict, handlers.CreateKey)
	management.DELETE("/keys/:id", middlewares.DemoModeRestrict, handlers.RevokeKey)
	management.DELETE("/keys/:id/record", middlewares.DemoModeRestrict, handlers.DeleteKeyRecord)
	management.GET("/oauth-clients", middlewares.DemoModeRestrict, handlers.ListOAuthClients)
	management.POST("/oauth-clients", middlewares.DemoModeRestrict, handlers.CreateOAuthClient)
	management.DELETE("/oauth-clients/:id", middlewares.DemoModeRestrict, handlers.RevokeOAuthClient)
	management.DELETE("/oauth-clients/:id/record", middlewares.DemoModeRestrict, handlers.DeleteOAuthClientRecord)
	management.GET("/grants", middlewares.DemoModeRestrict, handlers.ListGrants)
	management.DELETE("/grants/:id", middlewares.DemoModeRestrict, handlers.RevokeGrant)
	management.DELETE("/grants/:id/record", middlewares.DemoModeRestrict, handlers.DeleteGrantRecord)
	management.GET("/consents/:id", middlewares.DemoModeRestrict, handlers.GetConsent)
	management.POST("/consents/:id", middlewares.DemoModeRestrict, handlers.DecideConsent)
}

// IsMCPPath identifies routes that can carry access credentials or OAuth parameters.
func IsMCPPath(path string) bool {
	return path == "/api/mcp" || strings.HasPrefix(path, "/api/mcp/") ||
		strings.HasPrefix(path, "/api/v1/mcp/") || strings.HasPrefix(path, "/.well-known/oauth-")
}
