package claude

import (
	"context"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	fakeAuthEnv          = "FAKE_CLAUDE_AUTH"
	fakeVersionEnv       = "FAKE_CLAUDE_VERSION"
	fakeVersionFailsEnv  = "FAKE_CLAUDE_VERSION_FAILS"
	fakeCLIFailedCode    = 3
	fakeCLIUnexpectedUse = 4
)

func TestMain(m *testing.M) {
	if authJSON, isFakeCLI := os.LookupEnv(fakeAuthEnv); isFakeCLI {
		os.Exit(answerAsClaude(os.Args[1:], authJSON))
	}
	os.Exit(m.Run())
}

func answerAsClaude(args []string, authJSON string) int {
	if len(args) == 0 {
		return fakeCLIUnexpectedUse
	}
	switch args[0] {
	case "auth":
		return printAnswer(authJSON, 0)
	case "--version":
		if os.Getenv(fakeVersionFailsEnv) != "" {
			return printAnswer(os.Getenv(fakeVersionEnv), fakeCLIFailedCode)
		}
		return printAnswer(os.Getenv(fakeVersionEnv), 0)
	}
	return fakeCLIUnexpectedUse
}

func printAnswer(answer string, code int) int {
	if _, err := os.Stdout.WriteString(answer + "\n"); err != nil {
		return fakeCLIUnexpectedUse
	}
	return code
}

func fakeClaudeVersion(t *testing.T, authJSON, versionLine string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locate the test binary: %v", err)
	}
	t.Setenv(fakeAuthEnv, authJSON)
	t.Setenv(fakeVersionEnv, versionLine)
	return self
}

func TestProbeReportsTheVersionTheCLIPrints(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, "2.1.4 (Claude Code)")
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "2.1.4" {
		t.Fatalf("report = %+v, want OK with version 2.1.4", report)
	}
}

func TestProbeKeepsTheVersionWhenNotLoggedIn(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": false}`, "2.1.4 (Claude Code)")
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOff || report.Version != "2.1.4" {
		t.Fatalf("report = %+v, want off with version 2.1.4", report)
	}
}

func TestProbeVersionIsEmptyWhenTheOutputHasNoNumber(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, "something unexpected")
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "" {
		t.Fatalf("report = %+v, want OK with no version", report)
	}
}

func TestProbeVersionIsEmptyWhenTheVersionCommandFails(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, "2.1.4")
	t.Setenv(fakeVersionFailsEnv, "1")
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "" {
		t.Fatalf("report = %+v, want OK with no version", report)
	}
}
