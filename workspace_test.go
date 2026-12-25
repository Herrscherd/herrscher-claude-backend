package claude

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func readJSONObject(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc := make(map[string]any)
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return doc
}

func objectOf(t *testing.T, value any) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value %v is not an object", value)
	}
	return object
}

func listOf(t *testing.T, value any) []any {
	t.Helper()
	list, ok := value.([]any)
	if !ok {
		t.Fatalf("value %v is not a list", value)
	}
	return list
}

func TestPreparedMCPConfigListsEnabledServersWithTheirTransport(t *testing.T) {
	dir := t.TempDir()
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir: dir,
		Servers: []contracts.MCPServer{
			{Name: "files", Command: "files-mcp", Args: []string{"--root", "/work"}, Env: map[string]string{"TOKEN_FILE": "/x"}},
			{Name: "remote", URL: "https://mcp.example/v1", Headers: map[string]string{"X-Scope": "team"}},
			{Name: "parked", Command: "parked-mcp", Disabled: true},
		},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	servers := objectOf(t, readJSONObject(t, filepath.Join(dir, ".mcp.json"))["mcpServers"])
	if len(servers) != 2 {
		t.Fatalf("servers = %v, want the two enabled ones", servers)
	}
	files := objectOf(t, servers["files"])
	if files["type"] != "stdio" || files["command"] != "files-mcp" {
		t.Fatalf("files entry = %v, want a stdio command", files)
	}
	remote := objectOf(t, servers["remote"])
	if remote["type"] != "http" || remote["url"] != "https://mcp.example/v1" {
		t.Fatalf("remote entry = %v, want an http URL", remote)
	}
	if _, parked := servers["parked"]; parked {
		t.Fatalf("disabled server was written: %v", servers)
	}
}

func TestPreparedSettingsGroupEachHookUnderItsEventWithQuotedWords(t *testing.T) {
	dir := t.TempDir()
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir:   dir,
		Agent: "rho",
		Hooks: []contracts.Hook{{Event: "PreToolUse", Command: []string{"/opt/my bin/herrscher", "approve", "--rtk"}}},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	hooks := objectOf(t, readJSONObject(t, filepath.Join(dir, ".claude", "settings.json"))["hooks"])
	groups := listOf(t, hooks["PreToolUse"])
	handlers := listOf(t, objectOf(t, groups[0])["hooks"])
	handler := objectOf(t, handlers[0])
	if got, want := handler["command"], "'/opt/my bin/herrscher' approve --rtk"; got != want {
		t.Fatalf("command = %q, want %q", got, want)
	}
}

func TestPreparedSettingsKeepTheUsersOwnHooks(t *testing.T) {
	dir := t.TempDir()
	existing := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"user-hook"}]}]},"theme":"dark"}`
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir:   dir,
		Agent: "rho",
		Hooks: []contracts.Hook{{Event: "PreToolUse", Command: []string{"herrscher", "approve"}}},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	doc := readJSONObject(t, filepath.Join(dir, ".claude", "settings.json"))
	if doc["theme"] != "dark" {
		t.Fatalf("theme = %v, the user's setting was lost", doc["theme"])
	}
	groups := listOf(t, objectOf(t, doc["hooks"])["PreToolUse"])
	if len(groups) != 2 {
		t.Fatalf("PreToolUse groups = %d, want the user's group and the herrscher one", len(groups))
	}
}

func TestPreparingTwiceAddsEachHookGroupOnce(t *testing.T) {
	dir := t.TempDir()
	session := contracts.Workspace{
		Dir:   dir,
		Agent: "rho",
		Hooks: []contracts.Hook{{Event: "PreToolUse", Command: []string{"herrscher", "approve"}}},
	}
	for range 2 {
		if err := (workspacePreparer{}).PrepareWorkspace(context.Background(), session); err != nil {
			t.Fatalf("PrepareWorkspace: %v", err)
		}
	}
	hooks := objectOf(t, readJSONObject(t, filepath.Join(dir, ".claude", "settings.json"))["hooks"])
	groups := listOf(t, hooks["PreToolUse"])
	if len(groups) != 1 {
		t.Fatalf("PreToolUse groups = %d after two preparations, want 1", len(groups))
	}
}

func TestWorkspaceRefusesAnEmptyDirectory(t *testing.T) {
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{})
	if !errors.Is(err, workspace.ErrNoDirectory) {
		t.Fatalf("err = %v, want workspace.ErrNoDirectory", err)
	}
}

func TestWorkspaceRefusesAServerWithNeitherCommandNorURL(t *testing.T) {
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir:     t.TempDir(),
		Servers: []contracts.MCPServer{{Name: "empty"}},
	})
	if !errors.Is(err, ErrWorkspaceServer) {
		t.Fatalf("err = %v, want ErrWorkspaceServer", err)
	}
}

func TestWorkspaceRefusesAHooksValueThatIsNotAnObject(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(`{"hooks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir:   dir,
		Agent: "rho",
		Hooks: []contracts.Hook{{Event: "PreToolUse", Command: []string{"herrscher"}}},
	})
	if !errors.Is(err, ErrSettingsHooksShape) {
		t.Fatalf("err = %v, want ErrSettingsHooksShape", err)
	}
}

func TestShellWordQuotesOnlyWordsOutsideTheSafeSet(t *testing.T) {
	cases := map[string]string{
		"plain":      "plain",
		"with space": "'with space'",
		"it's":       `'it'\''s'`,
		"":           "''",
		"--flag=x,y": "--flag=x,y",
	}
	for input, want := range cases {
		if got := shellWord(input); got != want {
			t.Errorf("shellWord(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPreparedMCPConfigLeavesOutAServerTheSessionConfigurationCarries(t *testing.T) {
	dir := t.TempDir()
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{
		Dir: dir,
		Servers: []contracts.MCPServer{
			{Name: "remote", Command: "/opt/herrscher", Args: []string{"mcp", "relay", "remote", "https://mcp.example/v1"}, OAuth: true},
			{Name: "files", Command: "files-mcp"},
		},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	servers := objectOf(t, readJSONObject(t, filepath.Join(dir, ".mcp.json"))["mcpServers"])
	if _, twice := servers["remote"]; twice {
		t.Fatalf("the OAuth server is in the workspace file and in the session file: %v", servers)
	}
	if _, kept := servers["files"]; !kept {
		t.Fatalf("servers = %v, want the server that carries no session configuration", servers)
	}
}
