package claude

import (
	"context"
	"net/http"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPlanName(t *testing.T) {
	tests := []struct {
		name             string
		subscriptionType string
		rateLimitTier    string
		want             string
	}{
		{name: "max with the 20x tier", subscriptionType: "max", rateLimitTier: "default_claude_max_20x", want: "Ultra"},
		{name: "max with the 5x tier", subscriptionType: "max", rateLimitTier: "default_claude_max_5x", want: "Max"},
		{name: "max with an unknown tier", subscriptionType: "max", rateLimitTier: "default_claude_max", want: "Max"},
		{name: "max with 20x before a suffix", subscriptionType: "max", rateLimitTier: "default_claude_max_20x_legacy", want: "Max"},
		{name: "max without a tier", subscriptionType: "max", want: "Max"},
		{name: "ultra ignores the tier", subscriptionType: "ultra", rateLimitTier: "default_claude_max_5x", want: "Ultra"},
		{name: "ultra in upper case", subscriptionType: "ULTRA", want: "Ultra"},
		{name: "pro", subscriptionType: "pro", rateLimitTier: "default_claude_pro", want: "Pro"},
		{name: "team", subscriptionType: "team", rateLimitTier: "default_claude_team", want: "Team"},
		{name: "enterprise", subscriptionType: "enterprise", want: "Enterprise"},
		{name: "free", subscriptionType: "free", want: "Free"},
		{name: "known value in upper case", subscriptionType: "PRO", want: "Pro"},
		{name: "known value padded", subscriptionType: "  team  ", want: "Team"},
		{name: "other value gets an upper initial", subscriptionType: "custom", want: "Custom"},
		{name: "other value keeps the rest", subscriptionType: "bigPlan", want: "BigPlan"},
		{name: "tier ignored for pro", subscriptionType: "pro", rateLimitTier: "default_claude_max_20x", want: "Pro"},
		{name: "no subscription", want: ""},
		{name: "no subscription with a max tier", rateLimitTier: "default_claude_max_20x", want: ""},
		{name: "blank subscription", subscriptionType: "   ", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := planName(tt.subscriptionType, tt.rateLimitTier); got != tt.want {
				t.Fatalf("planName(%q, %q) = %q, want %q", tt.subscriptionType, tt.rateLimitTier, got, tt.want)
			}
		})
	}
}

func TestLimitsFromReportsThePlan(t *testing.T) {
	tests := []struct {
		name             string
		subscriptionType string
		rateLimitTier    string
		expiresAt        time.Time
		status           int
		body             string
		wantPlan         string
		wantLimits       int
		wantErr          bool
		wantCause        error
	}{
		{
			name:             "max 20x with usage",
			subscriptionType: "max",
			rateLimitTier:    "default_claude_max_20x",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusOK,
			body:             usageBody,
			wantPlan:         "Ultra",
			wantLimits:       3,
		},
		{
			name:             "pro without quota",
			subscriptionType: "pro",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusOK,
			body:             `{}`,
			wantPlan:         "Pro",
		},
		{
			name:             "pro with the usage refused",
			subscriptionType: "pro",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusForbidden,
			body:             `{}`,
			wantErr:          true,
			wantCause:        errUsageRefused,
		},
		{
			name:             "pro with a server error",
			subscriptionType: "pro",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusInternalServerError,
			body:             `{}`,
			wantErr:          true,
			wantCause:        errUsageRefused,
		},
		{
			name:             "pro with an unreadable usage body",
			subscriptionType: "pro",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusOK,
			body:             `{not json`,
			wantErr:          true,
		},
		{
			name:             "pro with an expired token",
			subscriptionType: "pro",
			expiresAt:        testNow().Add(-time.Minute),
			status:           http.StatusOK,
			body:             `{}`,
			wantErr:          true,
			wantCause:        contracts.ErrLimitsUnavailable,
		},
		{
			name:             "max with the token refused",
			subscriptionType: "max",
			rateLimitTier:    "default_claude_max_5x",
			expiresAt:        testNow().Add(time.Hour),
			status:           http.StatusUnauthorized,
			body:             `{}`,
			wantErr:          true,
			wantCause:        contracts.ErrLimitsUnauthorized,
		},
		{
			name:      "no plan and no quota",
			expiresAt: testNow().Add(time.Hour),
			status:    http.StatusOK,
			body:      `{}`,
			wantErr:   true,
			wantCause: errUsageUnknown,
		},
		{
			name:      "no plan and the usage refused",
			expiresAt: testNow().Add(time.Hour),
			status:    http.StatusForbidden,
			body:      `{}`,
			wantErr:   true,
			wantCause: errUsageRefused,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotAuth, gotBeta string
			server := usageServer(t, tt.status, tt.body, &gotAuth, &gotBeta)
			dir := writePlanCredentials(t, tt.expiresAt, tt.subscriptionType, tt.rateLimitTier)
			report, err := limitsFrom(context.Background(), contracts.ProbeAccess{Getenv: configEnv(dir), Models: familyModels()}, newUsageClient(), server.URL, testNow())
			if tt.wantErr {
				assertUsageFailure(t, err, tt.wantCause)
				return
			}
			if err != nil {
				t.Fatalf("limitsFrom: %v", err)
			}
			if report.Plan != tt.wantPlan {
				t.Fatalf("plan = %q, want %q", report.Plan, tt.wantPlan)
			}
			if len(report.Limits) != tt.wantLimits {
				t.Fatalf("got %d limits, want %d: %+v", len(report.Limits), tt.wantLimits, report.Limits)
			}
		})
	}
}
