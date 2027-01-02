package claude

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

func prepareInto(t *testing.T, dir string, session backend.Workspace) {
	t.Helper()
	session.Dir = dir
	if err := (workspacePreparer{}).PrepareWorkspace(context.Background(), session); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
}

func stringPointer(value string) *string {
	return &value
}

func TestMCPConfigIsWrittenWithTheHostsLayout(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{
		{Name: "files", Command: "files-mcp", Args: []string{"--root", "/work"}, Env: map[string]string{"TOKEN_FILE": "/x"}},
		{Name: "remote", URL: "https://mcp.example/v1", Headers: map[string]string{"X-Scope": "team"}},
	}})
	want := `{
  "mcpServers": {
    "files": {
      "type": "stdio",
      "command": "files-mcp",
      "args": [
        "--root",
        "/work"
      ],
      "env": {
        "TOKEN_FILE": "/x"
      }
    },
    "remote": {
      "type": "http",
      "url": "https://mcp.example/v1",
      "headers": {
        "X-Scope": "team"
      }
    }
  }
}
`
	if got := mustRead(t, filepath.Join(dir, mcpConfigFileName)); got != want {
		t.Fatalf(".mcp.json =\n%s\nwant\n%s", got, want)
	}
}

func TestMCPConfigAsksForAlwaysLoadedServersOnly(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{
		{Name: "heavy", Command: "heavy"},
		{Name: "core", Command: "core", AlwaysLoad: true},
		{Name: "remote", URL: "https://mcp.example/v1", AlwaysLoad: true},
	}})
	var document mcpDocument
	if err := json.Unmarshal([]byte(mustRead(t, filepath.Join(dir, mcpConfigFileName))), &document); err != nil {
		t.Fatalf("decode .mcp.json: %v", err)
	}
	if servers := document.MCPServers; servers["heavy"].AlwaysLoad || !servers["core"].AlwaysLoad || !servers["remote"].AlwaysLoad {
		t.Fatalf(".mcp.json = %+v, want alwaysLoad on core and remote only", servers)
	}
}

func TestMCPConfigWithNoServerIsAnEmptyMap(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{})
	want := "{\n  \"mcpServers\": {}\n}\n"
	if got := mustRead(t, filepath.Join(dir, mcpConfigFileName)); got != want {
		t.Fatalf(".mcp.json = %q, want %q", got, want)
	}
}

func TestInstructionsWithoutUserNotesAreThePersonaAlone(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Instructions: backend.Instructions{Persona: "Tu es Rho."}})
	if got := mustRead(t, filepath.Join(dir, claudeDirName, instructionsFileName)); got != "Tu es Rho." {
		t.Fatalf("CLAUDE.md = %q, want the persona alone", got)
	}
	if _, err := os.Stat(filepath.Join(dir, claudeDirName, userNotesFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("USER.md exists without user notes: %v", err)
	}
}

func TestInstructionsWithUserNotesImportThemAndWriteThem(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Instructions: backend.Instructions{Persona: "Tu es Rho.", User: stringPointer("Préfère le tutoiement.")}})
	if got, want := mustRead(t, filepath.Join(dir, claudeDirName, instructionsFileName)), "Tu es Rho.\n\n@USER.md\n"; got != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	if got, want := mustRead(t, filepath.Join(dir, claudeDirName, userNotesFileName)), "Préfère le tutoiement."; got != want {
		t.Fatalf("USER.md = %q, want %q", got, want)
	}
}

func TestEmptyUserNotesAreStillImportedAsAFile(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Instructions: backend.Instructions{Persona: "Tu es Rho.", User: stringPointer("")}})
	if got, want := mustRead(t, filepath.Join(dir, claudeDirName, instructionsFileName)), "Tu es Rho.\n\n@USER.md\n"; got != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	if got := mustRead(t, filepath.Join(dir, claudeDirName, userNotesFileName)); got != "" {
		t.Fatalf("USER.md = %q, want empty", got)
	}
}

func TestSettingsMergeTheModelServersAndHooks(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{
		Servers:  []backend.MCPServer{{Name: "files", Command: "files-mcp"}},
		Agent:    "rho",
		Hooks:    []backend.Hook{{Event: "PreToolUse", Command: []string{"herrscher", "approve"}}},
		Settings: []byte(`{"permissions":{"allow":["Read"]},"theme":"dark"}`),
	})
	want := `{
  "permissions": {
    "allow": [
      "Read"
    ]
  },
  "theme": "dark",
  "enabledMcpjsonServers": [
    "files"
  ],
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [
          {
            "command": "'herrscher' approve",
            "type": "command"
          }
        ],
        "matcher": "*"
      }
    ]
  }
}
`
	if got := mustRead(t, filepath.Join(dir, claudeDirName, settingsFileName)); got != want {
		t.Fatalf("settings.json =\n%s\nwant\n%s", got, want)
	}
}

func TestSettingsModelArraysAreUnitedWithTheUsersOwn(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, claudeDirName, settingsFileName), `{"permissions":{"allow":["Bash","Read"]}}`, 0o600)
	prepareInto(t, dir, backend.Workspace{Settings: []byte(`{"permissions":{"allow":["Read","Grep"]}}`)})
	got := mustRead(t, filepath.Join(dir, claudeDirName, settingsFileName))
	want := `{
  "permissions": {
    "allow": [
      "Bash",
      "Read",
      "Grep"
    ]
  }
}
`
	if got != want {
		t.Fatalf("settings.json =\n%s\nwant\n%s", got, want)
	}
}

func TestSettingsModelRefusesAScalarTheUserSetsDifferently(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, claudeDirName, settingsFileName), `{"theme":"light"}`, 0o600)
	err := prepareWorkspace(backend.Workspace{Dir: dir, Settings: []byte(`{"theme":"dark"}`)})
	if !errors.Is(err, errSettingsConflict) {
		t.Fatalf("err = %v, want errSettingsConflict", err)
	}
	if got := mustRead(t, filepath.Join(dir, claudeDirName, settingsFileName)); got != `{"theme":"light"}` {
		t.Fatalf("settings were rewritten despite the conflict: %s", got)
	}
}

func TestSettingsModelThatIsNotAnObjectIsRefused(t *testing.T) {
	err := prepareWorkspace(backend.Workspace{Dir: t.TempDir(), Settings: []byte(`["theme"]`)})
	if err == nil {
		t.Fatal("a settings model that is not an object was accepted")
	}
}

func TestDisabledServerIsNotEnabledInSettings(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{
		Servers: []backend.MCPServer{{Name: "files", Command: "files-mcp"}, {Name: "parked", Command: "parked", Disabled: true}},
		Agent:   "rho",
		Hooks:   oneHook(),
	})
	got := mustRead(t, filepath.Join(dir, claudeDirName, settingsFileName))
	if strings.Contains(got, "parked") {
		t.Fatalf("settings.json enables a disabled server:\n%s", got)
	}
}

func TestSelfToolsServerIsEnabledInTheLocalSettingsOnly(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{
		{Name: "files", Command: "files-mcp"},
		{Name: selfToolsServer, Command: "/usr/bin/herrscher", Args: []string{"mcp"}},
	}, Agent: "rho", Hooks: oneHook()})
	const want = "{\n  \"enabledMcpjsonServers\": [\n    \"herrscher\"\n  ]\n}\n"
	if got := mustRead(t, filepath.Join(dir, claudeDirName, localSettingsFileName)); got != want {
		t.Fatalf("settings.local.json = %q, want %q", got, want)
	}
	shared := mustRead(t, filepath.Join(dir, claudeDirName, settingsFileName))
	if strings.Contains(shared, selfToolsServer) {
		t.Fatalf("settings.json enables the self tools server:\n%s", shared)
	}
}

func TestLocalSettingsKeepTheServersAlreadyEnabled(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, claudeDirName, localSettingsFileName), `{"model":"x","enabledMcpjsonServers":["other"]}`, 0o600)
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{{Name: selfToolsServer, Command: "herrscher"}}})
	got := mustRead(t, filepath.Join(dir, claudeDirName, localSettingsFileName))
	want := "{\n  \"model\": \"x\",\n  \"enabledMcpjsonServers\": [\n    \"other\",\n    \"herrscher\"\n  ]\n}\n"
	if got != want {
		t.Fatalf("settings.local.json =\n%s\nwant\n%s", got, want)
	}
}

func TestLocalSettingsRefuseAnEnabledListThatIsNotNames(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, claudeDirName, localSettingsFileName), `{"enabledMcpjsonServers":"herrscher"}`, 0o600)
	err := prepareWorkspace(backend.Workspace{Dir: dir, Servers: []backend.MCPServer{{Name: selfToolsServer, Command: "herrscher"}}})
	if !errors.Is(err, ErrSettingsEnabledList) {
		t.Fatalf("err = %v, want ErrSettingsEnabledList", err)
	}
}

func TestLocalSettingsAreNotWrittenWithoutTheSelfToolsServer(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{{Name: "files", Command: "files-mcp"}}})
	if _, err := os.Stat(filepath.Join(dir, claudeDirName, localSettingsFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("settings.local.json exists without the self tools server: %v", err)
	}
}

func TestPreparingTwiceWritesTheSameBytes(t *testing.T) {
	dir := t.TempDir()
	session := backend.Workspace{
		Servers:      []backend.MCPServer{{Name: "files", Command: "files-mcp", Env: map[string]string{"A": "1"}}, {Name: selfToolsServer, Command: "herrscher"}},
		Agent:        "rho",
		Hooks:        oneHook(),
		Settings:     []byte(`{"permissions":{"allow":["Read"]}}`),
		Instructions: backend.Instructions{Persona: "Tu es Rho.", User: stringPointer("notes")},
	}
	prepareInto(t, dir, session)
	first := snapshotWorkspace(t, dir)
	prepareInto(t, dir, session)
	second := snapshotWorkspace(t, dir)
	for name, content := range first {
		if second[name] != content {
			t.Fatalf("%s changed on the second preparation:\n%s\nwas\n%s", name, second[name], content)
		}
	}
}

func snapshotWorkspace(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	for _, name := range []string{
		mcpConfigFileName,
		filepath.Join(claudeDirName, settingsFileName),
		filepath.Join(claudeDirName, localSettingsFileName),
		filepath.Join(claudeDirName, instructionsFileName),
		filepath.Join(claudeDirName, userNotesFileName),
	} {
		files[name] = mustRead(t, filepath.Join(dir, name))
	}
	return files
}

func TestWriteFailureOfAnInstructionFileIsReturned(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, claudeDirName, instructionsFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	err := prepareWorkspace(backend.Workspace{Dir: dir, Instructions: backend.Instructions{Persona: "x"}})
	if !errors.Is(err, workspace.ErrNotRegular) {
		t.Fatalf("err = %v, want workspace.ErrNotRegular", err)
	}
}

func TestDeclaredOwnedWorktreePathsCoverEveryFileThePreparerWrites(t *testing.T) {
	owned := backendDeclaration().Owned.Worktree
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{
		Servers:      []backend.MCPServer{{Name: "files", Command: "files-mcp"}, {Name: selfToolsServer, Command: "herrscher"}},
		Agent:        "rho",
		Hooks:        oneHook(),
		Instructions: backend.Instructions{Persona: "x", User: stringPointer("y")},
	})
	for _, written := range []string{
		mcpConfigFileName,
		filepath.Join(claudeDirName, settingsFileName),
		filepath.Join(claudeDirName, localSettingsFileName),
		filepath.Join(claudeDirName, instructionsFileName),
		filepath.Join(claudeDirName, userNotesFileName),
	} {
		if !slices.Contains(owned, filepath.ToSlash(written)) {
			t.Fatalf("%s is written but not declared owned in %v", written, owned)
		}
	}
}

func TestDeclaredMCPFileHoldsTheServersUnderTheDeclaredSection(t *testing.T) {
	declared := backendDeclaration().MCPFiles
	dir := t.TempDir()
	prepareInto(t, dir, backend.Workspace{Servers: []backend.MCPServer{{Name: "docs", Command: "docs-mcp"}}})
	if raw := mustRead(t, filepath.Join(dir, declared.Worktree)); !strings.Contains(raw, declared.Section) || !strings.Contains(raw, "docs-mcp") {
		t.Fatalf("%s =\n%s\nwant docs-mcp under %s", declared.Worktree, raw, declared.Section)
	}
}
