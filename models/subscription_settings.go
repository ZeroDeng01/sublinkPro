package models

import "strconv"

const (
	SystemDomainSetting      = "system_domain"
	CrossAirportDedupSetting = "cross_airport_dedup_enabled"
)

type GlobalNodeProcessing struct {
	NodeNameWhitelist  string `json:"nodeNameWhitelist"`
	NodeNameBlacklist  string `json:"nodeNameBlacklist"`
	ProtocolWhitelist  string `json:"protocolWhitelist"`
	ProtocolBlacklist  string `json:"protocolBlacklist"`
	NodeNamePreprocess string `json:"nodeNamePreprocess"`
}

func GetGlobalNodeProcessing() (GlobalNodeProcessing, error) {
	values, err := GetSettings([]string{
		"global_node_name_whitelist", "global_node_name_blacklist", "global_protocol_whitelist",
		"global_protocol_blacklist", "global_node_name_preprocess",
	})
	return GlobalNodeProcessing{
		NodeNameWhitelist: values["global_node_name_whitelist"], NodeNameBlacklist: values["global_node_name_blacklist"],
		ProtocolWhitelist: values["global_protocol_whitelist"], ProtocolBlacklist: values["global_protocol_blacklist"],
		NodeNamePreprocess: values["global_node_name_preprocess"],
	}, err
}

func (settings GlobalNodeProcessing) Save() error {
	return SetSettings([]SystemSetting{
		{Key: "global_node_name_whitelist", Value: settings.NodeNameWhitelist},
		{Key: "global_node_name_blacklist", Value: settings.NodeNameBlacklist},
		{Key: "global_protocol_whitelist", Value: settings.ProtocolWhitelist},
		{Key: "global_protocol_blacklist", Value: settings.ProtocolBlacklist},
		{Key: "global_node_name_preprocess", Value: settings.NodeNamePreprocess},
	})
}

func SetCrossAirportDedup(enabled bool) error {
	return SetSetting(CrossAirportDedupSetting, strconv.FormatBool(enabled))
}
