package claude

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func fakeClaudeVersion(t *testing.T, authJSON, versionCommand string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = --version ]; then\n" +
		"  " + versionCommand + "\n" +
		"  exit 0\n" +
		"fi\n" +
		"if [ \"$1\" = auth ]; then\n" +
		"  echo '" + authJSON + "'\n" +
		"  exit 0\n" +
		"fi\n" +
		"exit 1\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake claude: %v", err)
	}
	return binary
}

func TestProbeReportsTheVersionTheCLIPrints(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, `echo '2.1.4 (Claude Code)'`)
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "2.1.4" {
		t.Fatalf("report = %+v, want OK with version 2.1.4", report)
	}
}

func TestProbeKeepsTheVersionWhenNotLoggedIn(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": false}`, `echo '2.1.4 (Claude Code)'`)
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOff || report.Version != "2.1.4" {
		t.Fatalf("report = %+v, want off with version 2.1.4", report)
	}
}

func TestProbeVersionIsEmptyWhenTheOutputHasNoNumber(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, `echo 'something unexpected'`)
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "" {
		t.Fatalf("report = %+v, want OK with no version", report)
	}
}

func TestProbeVersionIsEmptyWhenTheVersionCommandFails(t *testing.T) {
	binary := fakeClaudeVersion(t, `{"loggedIn": true}`, `echo '2.1.4'; exit 3`)
	report := probe(context.Background(), probeAccess(binary, "", false))
	if report.State != contracts.HealthOK || report.Version != "" {
		t.Fatalf("report = %+v, want OK with no version", report)
	}
}
