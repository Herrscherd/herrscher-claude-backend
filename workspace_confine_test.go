package claude

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func prepareWorkspace(workspace contracts.Workspace) error {
	return workspacePreparer{}.PrepareWorkspace(context.Background(), workspace)
}

func mustWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), workspaceDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func oneServer() []contracts.MCPServer {
	return []contracts.MCPServer{{Name: "tools", Command: "run"}}
}

func oneHook() []contracts.Hook {
	return []contracts.Hook{{Event: "PreToolUse", Command: []string{"guard"}}}
}

func TestWorkspaceRefusesAnMCPConfigLinkedOutOfTheWorkspace(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim.json")
	mustWrite(t, victim, "original", 0o600)
	linkOrSkip(t, victim, filepath.Join(dir, mcpConfigFileName))

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Servers: oneServer()}); err == nil {
		t.Fatal("an MCP config that links out of the workspace was written")
	}
	if got := mustRead(t, victim); got != "original" {
		t.Fatalf("the file outside the workspace was overwritten: %q", got)
	}
}

func TestWorkspaceRefusesAClaudeFolderLinkedOutOfTheWorkspace(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	linkOrSkip(t, outside, filepath.Join(dir, claudeDirName))

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Agent: "rho", Hooks: oneHook()}); err == nil {
		t.Fatal("settings were written through a .claude folder linked out of the workspace")
	}
	if _, err := os.Stat(filepath.Join(outside, settingsFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a settings file appeared outside the workspace: %v", err)
	}
}

func TestWorkspaceRefusesASettingsFileLinkedOutOfTheWorkspace(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim.json")
	mustWrite(t, victim, `{"keep":true}`, 0o600)
	mustWrite(t, filepath.Join(dir, claudeDirName, ".keep"), "", 0o600)
	linkOrSkip(t, victim, filepath.Join(dir, claudeDirName, settingsFileName))

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Agent: "rho", Hooks: oneHook()}); err == nil {
		t.Fatal("a settings file that links out of the workspace was written")
	}
	if got := mustRead(t, victim); got != `{"keep":true}` {
		t.Fatalf("the settings file outside the workspace was overwritten: %q", got)
	}
}

func TestWorkspaceTightensTheModeOfAnExistingMCPConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, mcpConfigFileName)
	mustWrite(t, path, "{}", 0o644)

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Servers: oneServer()}); err != nil {
		t.Fatalf("prepareWorkspace: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != workspaceFileMode {
		t.Fatalf("mode = %v, want %v", info.Mode().Perm(), os.FileMode(workspaceFileMode))
	}
}

func TestWorkspaceRefusesAHookWithoutAnEvent(t *testing.T) {
	err := prepareWorkspace(contracts.Workspace{Dir: t.TempDir(), Agent: "rho", Hooks: []contracts.Hook{{Command: []string{"guard"}}}})
	if !errors.Is(err, ErrWorkspaceHook) {
		t.Fatalf("err = %v, want ErrWorkspaceHook", err)
	}
}

func TestWorkspaceRefusesAnEventThatIsNotAListOfGroups(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, claudeDirName, settingsFileName), `{"hooks":{"PreToolUse":"not a list"}}`, 0o600)

	err := prepareWorkspace(contracts.Workspace{Dir: dir, Agent: "rho", Hooks: oneHook()})
	if !errors.Is(err, ErrSettingsEventListing) {
		t.Fatalf("err = %v, want ErrSettingsEventListing", err)
	}
}

func TestWorkspaceLeavesSettingsUntouchedWithoutAnyManagedValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, claudeDirName, settingsFileName)
	const original = `{"theme":"dark","limit":9007199254740993}`
	mustWrite(t, path, original, 0o600)

	if err := prepareWorkspace(contracts.Workspace{Dir: dir}); err != nil {
		t.Fatalf("prepareWorkspace: %v", err)
	}
	if got := mustRead(t, path); got != original {
		t.Fatalf("settings without hooks were rewritten: %s", got)
	}
}

func TestWorkspaceKeepsTheNumbersAndMarkupOfTheUsersSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, claudeDirName, settingsFileName)
	mustWrite(t, path, `{"env":{"NOTE":"a<b&c"},"limit":9007199254740993}`, 0o600)

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Agent: "rho", Hooks: oneHook()}); err != nil {
		t.Fatalf("prepareWorkspace: %v", err)
	}
	got := mustRead(t, path)
	for _, want := range []string{`"a<b&c"`, `"limit": 9007199254740993`} {
		if !strings.Contains(got, want) {
			t.Fatalf("settings lost %s:\n%s", want, got)
		}
	}
}

func TestWorkspaceNeverWritesIntoAnExistingFileOfAnotherMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, mcpConfigFileName)
	mustWrite(t, path, "old", 0o644)
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	if err = prepareWorkspace(contracts.Workspace{Dir: dir, Servers: oneServer()}); err != nil {
		t.Fatalf("prepareWorkspace: %v", err)
	}
	stale, readErr := io.ReadAll(reader)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(stale) != "old" {
		t.Fatalf("the 0644 file that existed before received %q", stale)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != workspaceFileMode {
		t.Fatalf("mode = %v, want %v", info.Mode().Perm(), os.FileMode(workspaceFileMode))
	}
}

func TestWorkspaceKeepsTheOrderOfTheUsersSettingsKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, claudeDirName, settingsFileName)
	mustWrite(t, path, `{"zeta":1,"alpha":{"second":2,"first":1},"hooks":{"Stop":[]},"beta":true}`, 0o600)

	if err := prepareWorkspace(contracts.Workspace{Dir: dir, Agent: "rho", Hooks: oneHook()}); err != nil {
		t.Fatalf("prepareWorkspace: %v", err)
	}
	got := mustRead(t, path)
	order := []string{`"zeta"`, `"alpha"`, `"second"`, `"first"`, `"hooks"`, `"beta"`}
	last := -1
	for _, key := range order {
		at := strings.Index(got, key)
		if at <= last {
			t.Fatalf("key %s is out of the user's order in:\n%s", key, got)
		}
		last = at
	}
}
