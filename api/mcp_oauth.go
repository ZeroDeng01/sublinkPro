package api

import (
	"errors"
	"net/http"
	"time"

	"sublink/models"
	mcpservice "sublink/services/mcp"
	"sublink/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (m *MCP) Metadata(c *gin.Context) {
	m.server.Metadata(c.Writer, c.Request)
}

func (m *MCP) Authorize(c *gin.Context) {
	m.server.Authorize(c.Writer, c.Request, c.ClientIP())
}

func (m *MCP) Token(c *gin.Context) {
	m.server.Token(c.Writer, c.Request, c.ClientIP())
}

func (m *MCP) Revoke(c *gin.Context) {
	m.server.Revoke(c.Writer, c.Request, c.ClientIP())
}

func (m *MCP) ListOAuthClients(c *gin.Context) {
	clients, err := models.OpenMCPOAuth(c.Request.Context()).Clients()
	if err != nil {
		mcpUnavailable(c)
		return
	}
	utils.OkWithData(c, clients)
}

func (m *MCP) CreateOAuthClient(c *gin.Context) {
	var input mcpservice.NewOAuthClient
	if c.ShouldBindJSON(&input) != nil {
		mcpInvalid(c, "mcp.errors.invalidClient", "Invalid OAuth client.")
		return
	}
	result, err := m.server.CreateOAuthClient(c.Request.Context(), input)
	switch {
	case errors.Is(err, mcpservice.ErrInvalidClient):
		mcpInvalid(c, "mcp.errors.invalidClient", err.Error())
	case err != nil:
		mcpUnavailable(c)
	default:
		utils.OkWithData(c, result)
	}
}

func (m *MCP) RevokeOAuthClient(c *gin.Context) {
	id := c.Param("id")
	if !mcpID(c, id) {
		return
	}
	if err := models.OpenMCPOAuth(c.Request.Context()).RevokeClient(id, time.Now().UTC()); err != nil {
		mcpUnavailable(c)
		return
	}
	utils.Ok(c)
}

func (m *MCP) DeleteOAuthClientRecord(c *gin.Context) {
	id := c.Param("id")
	if !mcpID(c, id) {
		return
	}
	mcpDeleteResult(c, models.OpenMCPOAuth(c.Request.Context()).DeleteRevokedClient(id))
}

func (m *MCP) ListGrants(c *gin.Context) {
	user := mcpAdmin(c)
	items, err := models.OpenMCPOAuth(c.Request.Context()).Grants(user.ID)
	if err != nil {
		mcpUnavailable(c)
		return
	}
	settings, err := mcpservice.GetSettings()
	if err != nil {
		mcpUnavailable(c)
		return
	}
	now := time.Now().UTC()
	sign := models.GenerateCredentialSign(user.Username, user.Password)
	grants := make([]gin.H, 0, len(items))
	for _, grant := range items {
		grants = append(grants, gin.H{
			"id": grant.ID, "clientId": grant.ClientID, "permissions": grant.Permissions,
			"createdAt": grant.CreatedAt, "expiresAt": grant.ExpiresAt,
			"active": grant.Active(now, settings.Epoch, sign),
		})
	}
	utils.OkWithData(c, grants)
}

func (m *MCP) RevokeGrant(c *gin.Context) {
	id := c.Param("id")
	if !mcpID(c, id) {
		return
	}
	if err := models.OpenMCPOAuth(c.Request.Context()).RevokeGrant(id, mcpAdmin(c).ID, time.Now().UTC()); err != nil {
		mcpUnavailable(c)
		return
	}
	utils.Ok(c)
}

func (m *MCP) DeleteGrantRecord(c *gin.Context) {
	id := c.Param("id")
	if !mcpID(c, id) {
		return
	}
	settings, err := mcpservice.GetSettings()
	if err != nil {
		mcpUnavailable(c)
		return
	}
	user := mcpAdmin(c)
	sign := models.GenerateCredentialSign(user.Username, user.Password)
	mcpDeleteResult(c, models.OpenMCPOAuth(c.Request.Context()).DeleteInactiveGrant(id, user.ID, time.Now().UTC(), settings.Epoch, sign))
}

func (m *MCP) GetConsent(c *gin.Context) {
	if !mcpservice.SecureTransport(c.Request) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	id := c.Param("id")
	token := c.GetString("mcpSession")
	result, err := mcpservice.ReadConsent(c.Request.Context(), id, mcpAdmin(c), token)
	if consentError(c, err) {
		return
	}
	utils.OkWithData(c, result)
}

func (m *MCP) DecideConsent(c *gin.Context) {
	if !mcpservice.SecureTransport(c.Request) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var input mcpservice.ConsentDecision
	if c.ShouldBindJSON(&input) != nil {
		mcpInvalid(c, "mcp.errors.invalidConsent", "Invalid consent decision.")
		return
	}
	token := c.GetString("mcpSession")
	redirect, err := m.server.DecideConsent(c.Request.Context(), c.Param("id"), mcpAdmin(c), token, input)
	if consentError(c, err) {
		return
	}
	utils.OkWithData(c, gin.H{"redirectUrl": redirect})
}

func consentError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, mcpservice.ErrConsent):
		utils.ResultI18n(c, http.StatusNotFound, http.StatusNotFound, "Authorization request unavailable.", nil, "mcp.errors.invalidConsent", nil)
	case errors.Is(err, mcpservice.ErrInvalidKey):
		mcpInvalid(c, "mcp.errors.invalidPermissions", "Select permissions within the client's allowed scope.")
	case err != nil:
		mcpUnavailable(c)
	default:
		return false
	}
	return true
}

func mcpID(c *gin.Context, id string) bool {
	if len(id) != 36 || uuid.Validate(id) != nil {
		mcpInvalid(c, "mcp.errors.invalidKey", "Invalid credential ID.")
		return false
	}
	return true
}
