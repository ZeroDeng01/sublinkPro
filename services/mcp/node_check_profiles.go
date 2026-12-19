package mcp

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"sublink/models"
	"sublink/services/scheduler"

	"gorm.io/gorm"
)

type checkProfileInput struct {
	ID                 int      `json:"id,omitempty" jsonschema:"Omit to create a profile"`
	Name               string   `json:"name"`
	Mode               string   `json:"mode" jsonschema:"tcp or mihomo"`
	Timeout            int      `json:"timeoutSeconds"`
	LatencyConcurrency int      `json:"latencyConcurrency,omitempty"`
	SpeedConcurrency   int      `json:"speedConcurrency,omitempty"`
	Scheduled          bool     `json:"scheduled"`
	CronExpr           string   `json:"cronExpr,omitempty"`
	Groups             []string `json:"groups,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	DetectCountry      bool     `json:"detectCountry,omitempty"`
	DetectQuality      bool     `json:"detectQuality,omitempty"`
	DetectUnlock       bool     `json:"detectUnlock,omitempty"`
	UnlockProviders    []string `json:"unlockProviders,omitempty"`
	TestURL            *string  `json:"testUrl,omitempty" jsonschema:"HTTP or HTTPS speed test URL. Omit to preserve the saved URL."`
	LatencyURL         *string  `json:"latencyUrl,omitempty" jsonschema:"HTTP or HTTPS latency test URL. Omit to preserve the saved URL."`
}

func saveNodeCheckProfile(_ context.Context, _ requestState, input checkProfileInput) (checkProfileSummary, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.ID < 0 || input.Name == "" || len(input.Name) > 191 || input.Timeout < 1 || input.Timeout > 600 ||
		len(input.CronExpr) > 191 || len(input.UnlockProviders) > 64 ||
		!validCheckLabels(input.Groups) || !validCheckLabels(input.Tags) ||
		!validCheckURL(input.TestURL) || !validCheckURL(input.LatencyURL) {
		return checkProfileSummary{}, errArgument
	}
	defer scheduler.LockNodeCheckConfig()()
	existing, err := models.FindNodeCheckProfileByName(input.Name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return checkProfileSummary{}, err
	}
	if existing != nil && existing.ID != input.ID {
		return checkProfileSummary{}, errConflict
	}

	profile := models.NodeCheckProfile{IncludeHandshake: true, TrafficByGroup: true, TrafficBySource: true}
	var previous models.NodeCheckProfile
	if input.ID != 0 {
		current, err := models.GetNodeCheckProfileByID(input.ID)
		if err != nil {
			return checkProfileSummary{}, err
		}
		profile, previous = *current, *current
	}
	profile.Name, profile.Mode, profile.Timeout = input.Name, input.Mode, input.Timeout
	profile.Enabled, profile.CronExpr = input.Scheduled, input.CronExpr
	profile.LatencyConcurrency, profile.SpeedConcurrency = input.LatencyConcurrency, input.SpeedConcurrency
	profile.DetectCountry, profile.DetectQuality, profile.DetectUnlock = input.DetectCountry, input.DetectQuality, input.DetectUnlock
	profile.SetGroups(input.Groups)
	profile.SetTags(input.Tags)
	profile.SetUnlockProviders(models.NormalizeUnlockProviders(input.UnlockProviders))
	if input.TestURL != nil {
		profile.TestURL = *input.TestURL
	}
	if input.LatencyURL != nil {
		profile.LatencyURL = *input.LatencyURL
	}
	if scheduler.ValidateNodeCheckProfile(profile) != nil {
		return checkProfileSummary{}, errArgument
	}

	if profile.ID == 0 {
		err = profile.Add()
	} else {
		err = profile.Update()
	}
	if err != nil {
		return checkProfileSummary{}, err
	}
	if err := scheduler.GetSchedulerManager().UpdateNodeCheckProfileJob(profile.ID, profile.CronExpr, profile.Enabled); err != nil {
		if previous.ID == 0 {
			return checkProfileSummary{}, errors.Join(err, profile.Del())
		}
		return checkProfileSummary{}, errors.Join(err, previous.Update())
	}
	saved, err := models.GetNodeCheckProfileByID(profile.ID)
	if err != nil {
		return checkProfileSummary{}, err
	}
	return summarizeCheckProfile(*saved), nil
}

func validCheckLabels(labels []string) bool {
	return len(labels) <= 64 && !slices.ContainsFunc(labels, func(label string) bool {
		return strings.TrimSpace(label) == "" || len(label) > 191 || strings.Contains(label, ",")
	})
}

func validCheckURL(value *string) bool {
	if value == nil || *value == "" {
		return true
	}
	u, err := url.Parse(*value)
	return err == nil && len(*value) <= 2048 && u.User == nil &&
		u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https")
}
