package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"sublink/middlewares"
	"sublink/models"
	mcpservice "sublink/services/mcp"
	"sublink/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MCP struct {
	server *mcpservice.Server
}

func NewMCP(version string) *MCP {
	return &MCP{server: mcpservice.New(version)}
}

func (m *MCP) Protocol(c *gin.Context) {
	m.server.Serve(c.Writer, c.Request, c.ClientIP())
}

// MCPAdmin requires the existing administrator Web session in a header.
func MCPAdmin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	auth := c.Request.Header.Values("Authorization")
	if len(auth) != 1 || len(c.Request.Header.Values("X-API-Key")) != 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	raw, ok := strings.CutPrefix(auth[0], "Bearer ")
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	claims, err := middlewares.ParseToken(raw)
	if err != nil || claims.ExpiresAt == nil || !models.VerifyCredentialSign(claims.Username, claims.CredentialSign) ||
		(claims.PasskeyID > 0 && !models.PasskeyExistsForUser(claims.Username, claims.PasskeyID)) {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	cached := models.User{Username: claims.Username}
	if cached.Find() != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	user, err := models.FindMCPUser(c.Request.Context(), cached.ID)
	if err != nil || !mcpservice.IsAdmin(user) || claims.CredentialSign != models.GenerateCredentialSign(user.Username, user.Password) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Set("mcpAdmin", user)
	c.Set("mcpSession", raw)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	c.Next()
}

func mcpAdmin(c *gin.Context) models.User {
	user, _ := c.MustGet("mcpAdmin").(models.User)
	return user
}

func (m *MCP) GetSettings(c *gin.Context) {
	settings, err := mcpservice.GetSettings()
	if err != nil {
		mcpUnavailable(c)
		return
	}
	utils.OkWithData(c, gin.H{"settings": settings, "modules": m.server.Modules()})
}

func (m *MCP) PutSettings(c *gin.Context) {
	var update mcpservice.Settings
	if c.ShouldBindJSON(&update) != nil {
		mcpInvalid(c, "mcp.errors.invalidSettings", "Invalid MCP settings.")
		return
	}
	result, err := m.server.SaveSettings(update)
	switch {
	case errors.Is(err, mcpservice.ErrHTTPSRequired):
		mcpInvalid(c, "mcp.errors.httpsRequired", err.Error())
	case errors.Is(err, mcpservice.ErrInvalidOrigin):
		mcpInvalid(c, "mcp.errors.origin", err.Error())
	case errors.Is(err, mcpservice.ErrInvalidRateLimits):
		mcpInvalid(c, "mcp.errors.rateLimits", err.Error())
	case err != nil:
		mcpUnavailable(c)
	default:
		utils.OkWithData(c, result)
	}
}

func (m *MCP) ListKeys(c *gin.Context) {
	keys, err := models.ListMCPKeys(c.Request.Context(), mcpAdmin(c).ID)
	if err != nil {
		mcpUnavailable(c)
		return
	}
	utils.OkWithData(c, keys)
}

func (m *MCP) CreateKey(c *gin.Context) {
	var input mcpservice.NewKey
	if c.ShouldBindJSON(&input) != nil {
		mcpInvalid(c, "mcp.errors.invalidKey", "Invalid MCP key.")
		return
	}
	key, err := m.server.CreateKey(c.Request.Context(), mcpAdmin(c), input)
	switch {
	case errors.Is(err, mcpservice.ErrInvalidKey):
		mcpInvalid(c, "mcp.errors.invalidKey", err.Error())
	case err != nil:
		mcpUnavailable(c)
	default:
		utils.OkWithData(c, key)
	}
}

func (m *MCP) RevokeKey(c *gin.Context) {
	id := c.Param("id")
	if uuid.Validate(id) != nil || len(id) != 36 {
		mcpInvalid(c, "mcp.errors.invalidKey", "Invalid MCP key ID.")
		return
	}
	if err := models.RevokeMCPKey(c.Request.Context(), mcpAdmin(c).ID, id, time.Now().UTC()); err != nil {
		mcpUnavailable(c)
		return
	}
	utils.Ok(c)
}

func (m *MCP) DeleteKeyRecord(c *gin.Context) {
	id := c.Param("id")
	if !mcpID(c, id) {
		return
	}
	mcpDeleteResult(c, models.DeleteInactiveMCPKey(c.Request.Context(), mcpAdmin(c).ID, id, time.Now().UTC()))
}

func mcpDeleteResult(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrMCPRecordActive):
		utils.ResultI18n(c, http.StatusConflict, http.StatusConflict, "Revoke this record before deleting it.", nil, "mcp.errors.recordActive", nil)
	case errors.Is(err, gorm.ErrRecordNotFound):
		utils.ResultI18n(c, http.StatusNotFound, http.StatusNotFound, "This record no longer exists.", nil, "mcp.errors.recordMissing", nil)
	case err != nil:
		mcpUnavailable(c)
	default:
		utils.Ok(c)
	}
}

func mcpInvalid(c *gin.Context, key, message string) {
	utils.ResultI18n(c, http.StatusBadRequest, http.StatusBadRequest, message, nil, key, nil)
}

func mcpUnavailable(c *gin.Context) {
	utils.ResultI18n(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "MCP is unavailable.", nil, "mcp.errors.unavailable", nil)
}
