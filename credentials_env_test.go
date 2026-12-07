package claude

import (
	"context"
	"net/http"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func envWithToken(token, dir string) func(string) string {
	return func(name string) string {
		switch name {
		case oauthEnvName:
			return token
		case contracts.EnvClaudeConfigDir:
			return dir
		}
		return ""
	}
}

type sentLimits struct {
	report contracts.LimitReport
	auth   string
}

func limitsSentWith(t *testing.T, getenv func(string) string) sentLimits {
	t.Helper()
	var sent sentLimits
	var gotBeta string
	server := usageServer(t, http.StatusOK, usageBody, &sent.auth, &gotBeta)
	report, err := limitsFrom(context.Background(), contracts.ProbeAccess{Getenv: getenv}, newUsageClient(), server.URL, testNow())
	if err != nil {
		t.Fatalf("limitsFrom: %v", err)
	}
	sent.report = report
	return sent
}

func TestEnvOAuthTokenIsSentTrimmed(t *testing.T) {
	sent := limitsSentWith(t, envWithToken(" "+testOAuthToken+" ", ""))
	if sent.auth != "Bearer "+testOAuthToken {
		t.Fatalf("Authorization = %q, want the trimmed env token", sent.auth)
	}
}

func TestEnvOAuthTokenWinsOverTheCredentialsFileAndNamesNoPlan(t *testing.T) {
	dir := writePlanCredentials(t, testNow().Add(-time.Hour), "max", "default_claude_max_20x")
	sent := limitsSentWith(t, envWithToken(testOAuthToken, dir))
	if sent.auth != "Bearer "+testOAuthToken {
		t.Fatalf("Authorization = %q, want the env token", sent.auth)
	}
	if sent.report.Plan != "" {
		t.Fatalf("plan = %q, want none for an env token", sent.report.Plan)
	}
	if len(sent.report.Limits) == 0 {
		t.Fatal("want the limits read with the env token")
	}
}

func TestBlankOAuthTokenFallsBackToTheCredentialsFile(t *testing.T) {
	dir := writePlanCredentials(t, testNow().Add(time.Hour), "pro", "")
	sent := limitsSentWith(t, envWithToken("   ", dir))
	if sent.auth != "Bearer "+testOAuthToken {
		t.Fatalf("Authorization = %q, want the credentials file token", sent.auth)
	}
	if sent.report.Plan != "Pro" {
		t.Fatalf("plan = %q, want Pro from the credentials file", sent.report.Plan)
	}
}
