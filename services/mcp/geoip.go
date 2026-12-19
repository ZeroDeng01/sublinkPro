package mcp

import (
	"context"
	"errors"
	"time"

	"sublink/services"
)

type geoIPConfigSummary struct {
	UseProxy    bool   `json:"useProxy"`
	HasProxy    bool   `json:"hasProxyLink"`
	LastUpdated string `json:"lastUpdate"`
}

type geoIPStatus struct {
	Available   bool      `json:"available"`
	Size        int64     `json:"size"`
	ModifiedAt  time.Time `json:"modifiedAt"`
	Downloading bool      `json:"downloading"`
	Progress    int       `json:"progress"`
	Failed      bool      `json:"failed"`
	Source      string    `json:"source"`
}

func (s *Server) registerGeoIP() {
	const module = "geoip"
	addRead(s, "geoip_settings", "Read GeoIP proxy and last update status without connection credentials.", module,
		func(context.Context, requestState, noArguments) (geoIPConfigSummary, error) {
			cfg, err := services.LoadGeoIPConfig()
			return geoIPConfigSummary{cfg.UseProxy, cfg.ProxyLink != "", cfg.LastUpdate}, err
		})
	addRead(s, "geoip_status", "Read database availability, download progress and latest outcome.", module,
		func(context.Context, requestState, noArguments) (geoIPStatus, error) {
			info, status := services.ReadGeoIPStatus()
			return geoIPStatus{info.Available, info.Size, info.ModTime, status.Downloading, status.Progress, status.Error != "", status.Source}, nil
		})
	addTool(s, "geoip_set_use_proxy", "Set whether the saved GeoIP download uses the configured proxy.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input enabledInput) (changeResult, error) {
			err := services.SetGeoIPProxyEnabled(input.Enabled)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "geoip_download", "Start a background GeoIP database download from the saved source.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			err := services.StartGeoIPDownload("manual")
			if errors.Is(err, services.ErrGeoIPDownloadActive) {
				err = errConflict
			}
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "geoip_cancel_download", "Cancel the current GeoIP database download.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			return changeResult{OK: services.CancelGeoIPDownload()}, nil
		})
}
