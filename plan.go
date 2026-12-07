package claude

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	planSubscriptionMax   = "max"
	planSubscriptionUltra = "ultra"
	planTierUltra         = "20x"
	planUltraName         = "Ultra"
	planMaxName           = "Max"
)

func planName(subscriptionType, rateLimitTier string) string {
	subscription := strings.TrimSpace(subscriptionType)
	switch strings.ToLower(subscription) {
	case "":
		return ""
	case planSubscriptionMax:
		return maxPlanName(rateLimitTier)
	case planSubscriptionUltra:
		return planUltraName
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
	if strings.HasSuffix(tier, planTierUltra) {
		return planUltraName
	}
	return planMaxName
}

func capitalizeInitial(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}
