package claude

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func renewedCredentials(t *testing.T) (string, time.Time) {
	t.Helper()
	renewed := testNow().Add(-2 * time.Hour)
	dir := writePlanCredentials(t, testNow().Add(time.Hour), "max", "default_claude_max_5x")
	if err := os.Chtimes(filepath.Join(dir, credentialsFileName), renewed, renewed); err != nil {
		t.Fatalf("set credentials time: %v", err)
	}
	return dir, renewed
}

func TestRenewedAtIsTheCredentialsFileModificationTime(t *testing.T) {
	dir, renewed := renewedCredentials(t)
	var gotAuth, gotBeta string
	server := usageServer(t, http.StatusOK, usageBody, &gotAuth, &gotBeta)
	report, err := limitsFrom(context.Background(), contracts.ProbeAccess{Getenv: configEnv(dir), Models: familyModels()}, newUsageClient(), server.URL, testNow())
	if err != nil {
		t.Fatalf("limitsFrom: %v", err)
	}
	if !report.RenewedAt.Equal(renewed) {
		t.Fatalf("RenewedAt = %v, want the credentials modification time %v", report.RenewedAt, renewed)
	}
}

func TestRenewedAtIsSetWhenOnlyThePlanIsKnown(t *testing.T) {
	dir, renewed := renewedCredentials(t)
	var gotAuth, gotBeta string
	server := usageServer(t, http.StatusOK, `{}`, &gotAuth, &gotBeta)
	report, err := limitsFrom(context.Background(), contracts.ProbeAccess{Getenv: configEnv(dir)}, newUsageClient(), server.URL, testNow())
	if err != nil {
		t.Fatalf("limitsFrom: %v", err)
	}
	if report.Plan != "Max" {
		t.Fatalf("plan = %q, want Max", report.Plan)
	}
	if !report.RenewedAt.Equal(renewed) {
		t.Fatalf("RenewedAt = %v, want %v", report.RenewedAt, renewed)
	}
}

func TestRenewedAtIsZeroForAnEnvironmentToken(t *testing.T) {
	dir, _ := renewedCredentials(t)
	sent := limitsSentWith(t, envWithToken(testOAuthToken, dir))
	if !sent.report.RenewedAt.IsZero() {
		t.Fatalf("RenewedAt = %v, want zero for an environment token", sent.report.RenewedAt)
	}
}
