package routers

import (
	"io/fs"

	"github.com/gin-gonic/gin"
)

// RegisterApplication installs the protocol, administration and public API routes.
func RegisterApplication(r *gin.Engine, version string, skillFS fs.FS) {
	User(r)
	AccessKey(r)
	MCP(r, version)
	Subcription(r)
	Nodes(r)
	Clients(r)
	Total(r)
	Templates(r)
	Version(r, version)
	Backup(r)
	Skill(r, skillFS)
	Script(r)
	SSE(r)
	Settings(r)
	ProxyGateway(r)
	Tag(r)
	Tasks(r)
	GeoIP(r)
	Host(r)
	RuleProviders(r)
	Share(r)
	Airport(r)
	GroupSort(r)
	NodeCheck(r)
	CountryRule(r)
}
