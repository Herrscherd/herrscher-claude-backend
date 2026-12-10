package claude

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func approvalHooks() []contracts.Hook {
	return []contracts.Hook{{Event: "PreToolUse", Command: []string{"/bin/herrscher", "approve", "hook"}, Timeout: 900 * time.Second}}
}

func onlyHandler(t *testing.T, path string) map[string]any {
	t.Helper()
	groups := listOf(t, objectOf(t, readJSONObject(t, path)["hooks"])["PreToolUse"])
	if len(groups) != 1 {
		t.Fatalf("%s holds %d hook groups, want 1", path, len(groups))
	}
	return objectOf(t, listOf(t, objectOf(t, groups[0])["hooks"])[0])
}

func TestSettingsCarryTheTimeoutOfTheHook(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, contracts.Workspace{Agent: "rho", Hooks: approvalHooks()})
	if got := onlyHandler(t, filepath.Join(dir, settingsRelative))["timeout"]; got != float64(900) {
		t.Fatalf("hook timeout = %v, want 900 seconds", got)
	}
}

func TestSettingsLeaveTheTimeoutToTheCLIWhenTheHookHasNone(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, contracts.Workspace{Agent: "rho", Hooks: oneHook()})
	if got, set := onlyHandler(t, filepath.Join(dir, settingsRelative))["timeout"]; set {
		t.Fatalf("hook timeout = %v, want none", got)
	}
}

func TestHooksOfASessionWithoutAgentLandInTheMachineSettings(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, contracts.Workspace{Hooks: approvalHooks()})
	if got := onlyHandler(t, filepath.Join(dir, localSettingsRelative))["timeout"]; got != float64(900) {
		t.Fatalf("hook timeout = %v, want 900 seconds", got)
	}
	if _, err := os.Stat(filepath.Join(dir, settingsRelative)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the settings file the repository may track was written: %v", err)
	}
}

func TestOAuthServersAreApprovedOnlyForAnAgent(t *testing.T) {
	for agent, want := range map[string]int{"": 1, "rho": 2} {
		dir := t.TempDir()
		prepareInto(t, dir, contracts.Workspace{Agent: agent, Servers: []contracts.MCPServer{
			{Name: "files", Command: "files-mcp"},
			{Name: "linear", Command: "herrscher", OAuth: true},
		}})
		approved := listOf(t, readJSONObject(t, filepath.Join(dir, settingsRelative))[managedServersKey])
		if len(approved) != want {
			t.Fatalf("agent %q: approved servers = %v, want %d", agent, approved, want)
		}
	}
}
