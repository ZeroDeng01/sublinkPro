package socks5

// PreservedSettingKeys identifies instance-local gateway configuration that must
// not be replaced by a backup from another instance. Credentials follow the
// destination's local encryption key.
func PreservedSettingKeys() []string {
	return []string{
		settingEnabled,
		settingListenAddress,
		settingPort,
		settingUsername,
		settingPassword,
		settingNodeID,
		settingSelection,
		settingRequireAuth,
		settingMaxAttempts,
		settingDialTimeoutSeconds,
		settingFailureCooldownSeconds,
		settingSpecificFallback,
		settingMaxConnections,
		settingMaxConnectionsPerClient,
		settingIdleTimeoutSeconds,
		settingMaxConnectionDurationSeconds,
		settingHealthCheckEnabled,
		settingHealthCheckIntervalSeconds,
		settingHealthCheckTimeoutSeconds,
		settingCandidateGroups,
		settingCandidateSources,
		settingCandidateProtocols,
		settingCandidateCountries,
		settingCandidateTags,
		settingStickySessionEnabled,
		settingStickySessionMode,
		settingStickySessionTTLSeconds,
		settingAccounts,
		settingListeners,
		settingRoutingProfiles,
	}
}
