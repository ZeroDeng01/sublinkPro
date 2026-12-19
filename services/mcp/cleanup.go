package mcp

import (
	"context"
	"time"

	"sublink/models"
	"sublink/utils"
)

func RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := models.OpenMCPOAuth(ctx).Cleanup(time.Now().UTC()); err != nil && ctx.Err() == nil {
			utils.Warn("MCP expired authorization cleanup failed")
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}
