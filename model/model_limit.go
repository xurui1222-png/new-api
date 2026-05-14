package model

import (
	"strings"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

func ParseModelLimits(limits string) []string {
	if strings.TrimSpace(limits) == "" {
		return []string{}
	}
	parts := strings.Split(limits, ",")
	models := make([]string, 0, len(parts))
	for _, part := range parts {
		modelName := strings.TrimSpace(part)
		if modelName != "" {
			models = append(models, modelName)
		}
	}
	return models
}

func ModelLimitsMap(limits string) map[string]bool {
	models := ParseModelLimits(limits)
	limitsMap := make(map[string]bool, len(models))
	for _, modelName := range models {
		limitsMap[ratio_setting.FormatMatchingModelName(modelName)] = true
	}
	return limitsMap
}

func IsModelLimitsEffective(enabled bool, limits string) bool {
	return enabled && len(ParseModelLimits(limits)) > 0
}

func IsModelInLimit(modelName string, limits map[string]bool) bool {
	if len(limits) == 0 {
		return false
	}
	_, ok := limits[ratio_setting.FormatMatchingModelName(modelName)]
	return ok
}

// SanitizeModelLimits trims, deduplicates, and joins model names with commas.
// An empty result means "all models allowed".
func SanitizeModelLimits(limits string) string {
	models := ParseModelLimits(limits)
	if len(models) == 0 {
		return ""
	}
	seen := make(map[string]struct{}, len(models))
	result := make([]string, 0, len(models))
	for _, m := range models {
		modelName := strings.TrimSpace(m)
		if modelName == "" {
			continue
		}
		key := ratio_setting.FormatMatchingModelName(modelName)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			result = append(result, modelName)
		}
	}
	return strings.Join(result, ",")
}

func FilterModelsByLimit(models []string, limits map[string]bool) []string {
	if len(limits) == 0 {
		return []string{}
	}
	filtered := make([]string, 0, len(models))
	for _, modelName := range models {
		if IsModelInLimit(modelName, limits) {
			filtered = append(filtered, modelName)
		}
	}
	return filtered
}
