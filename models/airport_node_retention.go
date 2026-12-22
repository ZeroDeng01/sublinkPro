package models

const (
	AirportRetentionOff    = "off"
	AirportRetentionPassed = "passed"
	AirportRetentionBelow  = "below"
	AirportRetentionAbove  = "above"
	AirportRetentionAny    = "any"
	AirportRetentionAll    = "all"
)

type AirportNodeRetention struct {
	DelayMode    string  `json:"delayMode"`
	MaxDelayMs   int32   `json:"maxDelayMs"`
	SpeedMode    string  `json:"speedMode"`
	MinSpeedMBps float64 `json:"minSpeedMBps"`
	Match        string  `json:"match"`
	MaxAgeHours  int32   `json:"maxAgeHours"`
}

func DefaultAirportNodeRetention() AirportNodeRetention {
	return AirportNodeRetention{
		DelayMode: AirportRetentionOff, SpeedMode: AirportRetentionOff,
		Match: AirportRetentionAny, MaxAgeHours: 24,
	}
}

func (p AirportNodeRetention) Enabled() bool {
	return p.DelayMode == AirportRetentionPassed || p.DelayMode == AirportRetentionBelow ||
		p.SpeedMode == AirportRetentionPassed || p.SpeedMode == AirportRetentionAbove
}
