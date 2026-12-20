package middlewares

import (
	"sublink/models"
	"sublink/services/geoip"
	"sublink/utils"
	"time"

	"github.com/gin-gonic/gin"
)

func GetIp(c *gin.Context) {
	c.Next()
	func() {
		subname, _ := c.Get("subname")
		shareIDVal, _ := c.Get("shareID")

		ip := c.ClientIP()

		// Get location from local GeoIP database
		addr, err := geoip.GetLocation(ip)
		if err != nil {
			utils.Error("Failed to get location for IP %s: %v", ip, err)
			addr = "Unknown"
		}

		var sub models.Subcription
		if subname, ok := subname.(string); ok {
			sub.Name = subname
		}
		err = sub.Find()
		if err != nil {
			utils.Error("查找订阅失败: %s", err.Error())
			return
		}

		// 获取shareID
		var shareID int
		if sid, ok := shareIDVal.(int); ok {
			shareID = sid
		}

		log := models.SubLogs{
			IP: ip, Addr: addr, SubcriptionID: sub.ID, ShareID: shareID,
			Date: time.Now().Format("2006-01-02 15:04:05"),
		}
		if err := models.RecordSubLog(c.Request.Context(), log); err != nil {
			utils.Error("写入订阅访问日志失败: %v", err)
		}
	}()

}
