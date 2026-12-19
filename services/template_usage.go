package services

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sublink/database"
	"sublink/models"
)

func normalizeTemplateUsageValue(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
}

func buildTemplateMatchValues(filename string) map[string]struct{} {
	normalizedFile := normalizeTemplateUsageValue(filename)
	fileName := filepath.Base(normalizedFile)
	values := []string{normalizedFile, fileName, "./template/" + fileName, "/template/" + fileName}
	matchValues := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = normalizeTemplateUsageValue(value)
		if value == "" {
			continue
		}
		matchValues[value] = struct{}{}
	}
	return matchValues
}

// GetTemplateUsageSubscriptions lists subscriptions referencing the template.
func GetTemplateUsageSubscriptions(filename string) ([]string, error) {
	var subs []models.Subcription
	if err := database.DB.Find(&subs).Error; err != nil {
		return nil, err
	}

	matchValues := buildTemplateMatchValues(filename)
	usedBy := make([]string, 0)

	for _, sub := range subs {
		var config struct {
			Clash string `json:"clash"`
			Surge string `json:"surge"`
		}

		if sub.Config != "" {
			if err := json.Unmarshal([]byte(sub.Config), &config); err != nil {
				continue
			}
		}

		clashValue := normalizeTemplateUsageValue(config.Clash)
		surgeValue := normalizeTemplateUsageValue(config.Surge)
		if _, ok := matchValues[clashValue]; ok {
			usedBy = append(usedBy, sub.Name)
			continue
		}
		if _, ok := matchValues[surgeValue]; ok {
			usedBy = append(usedBy, sub.Name)
		}
	}

	return usedBy, nil
}
