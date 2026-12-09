package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	mcpConfigFileName   = ".mcp.json"
	claudeDirName       = ".claude"
	settingsFileName    = "settings.json"
	mcpServersKey       = "mcpServers"
	hooksKey            = "hooks"
	typeKey             = "type"
	commandKey          = "command"
	hookCommandKind     = "command"
	hookMatchAll        = "*"
	stdioTransportName  = "stdio"
	httpTransportName   = "http"
	workspaceFileMode   = 0o600
	workspaceDirMode    = 0o700
	shellSafeCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./-_"
)

var (
	// ErrWorkspaceDirEmpty reports a workspace prepared with no directory to write into.
	ErrWorkspaceDirEmpty = errors.New("workspace directory is empty")
	// ErrWorkspaceServer reports an MCP server that declares neither a command nor a URL.
	ErrWorkspaceServer = errors.New("mcp server declares neither a command nor a URL")
	// ErrWorkspaceHook reports a hook that declares no event or no command.
	ErrWorkspaceHook = errors.New("hook declares no event or no command")
	// ErrSettingsHooksShape reports a settings file whose hooks value is not an object.
	ErrSettingsHooksShape = errors.New("claude settings hooks must be an object of event lists")
	// ErrSettingsEventListing reports a settings hook event whose value is not a list of groups.
	ErrSettingsEventListing = errors.New("claude settings event must be a list of hook groups")
)

type workspacePreparer struct{}

func (workspacePreparer) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	if workspace.Dir == "" {
		return ErrWorkspaceDirEmpty
	}
	if err := writeMCPConfig(workspace); err != nil {
		return fmt.Errorf("mcp config: %w", err)
	}
	if err := writeSettings(workspace); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

func writeMCPConfig(workspace contracts.Workspace) error {
	servers := make(map[string]any, len(workspace.Servers))
	for _, server := range workspace.Servers {
		if server.Disabled {
			continue
		}
		entry, err := mcpEntry(server)
		if err != nil {
			return err
		}
		servers[server.Name] = entry
	}
	return writeJSONFile(filepath.Join(workspace.Dir, mcpConfigFileName), map[string]any{mcpServersKey: servers})
}

func mcpEntry(server contracts.MCPServer) (map[string]any, error) {
	switch {
	case server.URL != "":
		entry := map[string]any{typeKey: httpTransportName, "url": server.URL}
		if len(server.Headers) > 0 {
			entry["headers"] = server.Headers
		}
		return entry, nil
	case server.Command != "":
		entry := map[string]any{typeKey: stdioTransportName, commandKey: server.Command}
		if len(server.Args) > 0 {
			entry["args"] = server.Args
		}
		if len(server.Env) > 0 {
			entry["env"] = server.Env
		}
		return entry, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrWorkspaceServer, server.Name)
	}
}

func writeSettings(workspace contracts.Workspace) error {
	doc, err := readSettings(workspace.Dir)
	if err != nil {
		return err
	}
	hooks, err := settingsHooks(doc)
	if err != nil {
		return err
	}
	for _, hook := range workspace.Hooks {
		if err := appendHookGroup(hooks, hook); err != nil {
			return err
		}
	}
	doc[hooksKey] = hooks
	claudeDir := filepath.Join(workspace.Dir, claudeDirName)
	if err := os.MkdirAll(claudeDir, workspaceDirMode); err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(claudeDir, settingsFileName), doc)
}

func readSettings(dir string) (map[string]any, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	raw, readErr := root.ReadFile(filepath.Join(claudeDirName, settingsFileName))
	if closeErr := root.Close(); closeErr != nil {
		return nil, closeErr
	}
	if errors.Is(readErr, os.ErrNotExist) {
		return make(map[string]any), nil
	}
	if readErr != nil {
		return nil, readErr
	}
	doc := make(map[string]any)
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return doc, nil
}

func settingsHooks(doc map[string]any) (map[string]any, error) {
	raw, present := doc[hooksKey]
	if !present || raw == nil {
		return make(map[string]any), nil
	}
	hooks, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrSettingsHooksShape
	}
	return hooks, nil
}

func appendHookGroup(hooks map[string]any, hook contracts.Hook) error {
	if hook.Event == "" || len(hook.Command) == 0 {
		return ErrWorkspaceHook
	}
	group := hookGroup(hook.Command)
	existing, err := eventGroups(hooks, hook.Event)
	if err != nil {
		return err
	}
	for _, have := range existing {
		if sameJSON(have, group) {
			return nil
		}
	}
	hooks[hook.Event] = append(existing, group)
	return nil
}

func sameJSON(left, right any) bool {
	leftRaw, leftErr := json.Marshal(left)
	rightRaw, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftRaw, rightRaw)
}

func eventGroups(hooks map[string]any, event string) ([]any, error) {
	raw, present := hooks[event]
	if !present || raw == nil {
		return nil, nil
	}
	groups, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSettingsEventListing, event)
	}
	return groups, nil
}

func hookGroup(command []string) map[string]any {
	handler := map[string]any{typeKey: hookCommandKind, commandKey: shellJoin(command)}
	return map[string]any{"matcher": hookMatchAll, hooksKey: []any{handler}}
}

func shellJoin(argv []string) string {
	words := make([]string, 0, len(argv))
	for _, arg := range argv {
		words = append(words, shellWord(arg))
	}
	return strings.Join(words, " ")
}

func shellWord(arg string) string {
	if isShellSafe(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

func isShellSafe(arg string) bool {
	if arg == "" {
		return false
	}
	for index := range len(arg) {
		if !strings.ContainsRune(shellSafeCharacters, rune(arg[index])) {
			return false
		}
	}
	return true
}

func writeJSONFile(path string, value any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), workspaceDirMode); err != nil {
		return err
	}
	return os.WriteFile(path, buffer.Bytes(), workspaceFileMode)
}
