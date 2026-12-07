package claude

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	planMax        = "max"
	planTwentyTier = "20x"
	planFiveTier   = "5x"
	planMaxTwenty  = "Max 20×"
	planMaxFive    = "Max 5×"
	planMaxDefault = "Max"
)

func planName(subscriptionType, rateLimitTier string) string {
	subscription := strings.TrimSpace(subscriptionType)
	switch strings.ToLower(subscription) {
	case "":
		return ""
	case planMax:
		return maxPlanName(rateLimitTier)
	case "pro":
		return "Pro"
	case "team":
		return "Team"
	case "enterprise":
		return "Enterprise"
	case "free":
		return "Free"
	}
	return capitalizeInitial(subscription)
}

func maxPlanName(rateLimitTier string) string {
	tier := strings.ToLower(strings.TrimSpace(rateLimitTier))
	switch {
	case strings.HasSuffix(tier, planTwentyTier):
		return planMaxTwenty
	case strings.HasSuffix(tier, planFiveTier):
		return planMaxFive
	}
	return planMaxDefault
}

func capitalizeInitial(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}
