package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	mcpConfigFileName      = ".mcp.json"
	claudeDirName          = ".claude"
	settingsFileName       = "settings.json"
	mcpServersKey          = "mcpServers"
	hooksKey               = "hooks"
	typeKey                = "type"
	commandKey             = "command"
	hookCommandKind        = "command"
	hookMatchAll           = "*"
	stdioTransportName     = "stdio"
	httpTransportName      = "http"
	workspaceFileMode      = 0o600
	workspaceDirMode       = 0o700
	workspaceStagingSuffix = ".staging"
	jsonNull               = "null"
	shellSafeCharacters    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./-_"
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
	errSettingsKey          = errors.New("claude settings object key is not a string")
	errSettingsDelim        = errors.New("claude settings is not a JSON object")
	// ErrWorkspacePath reports a workspace file that is not a regular file, such as a link or a folder.
	ErrWorkspacePath = errors.New("workspace file is not a regular file")
)

type workspacePreparer struct{}

func (workspacePreparer) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	if workspace.Dir == "" {
		return ErrWorkspaceDirEmpty
	}
	if err := os.MkdirAll(workspace.Dir, workspaceDirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(workspace.Dir)
	if err != nil {
		return err
	}
	if err := writeMCPConfig(root, workspace); err != nil {
		return errors.Join(fmt.Errorf("mcp config: %w", err), root.Close())
	}
	if err := writeSettings(root, workspace); err != nil {
		return errors.Join(fmt.Errorf("settings: %w", err), root.Close())
	}
	return root.Close()
}

func writeMCPConfig(root *os.Root, workspace contracts.Workspace) error {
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
	return writeJSONFile(root, mcpConfigFileName, map[string]any{mcpServersKey: servers})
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

func writeSettings(root *os.Root, workspace contracts.Workspace) error {
	if len(workspace.Hooks) == 0 {
		return nil
	}
	settings, err := readSettings(root)
	if err != nil {
		return err
	}
	hooks, err := settingsHooks(settings)
	if err != nil {
		return err
	}
	for _, hook := range workspace.Hooks {
		if hooks, err = appendHookGroup(hooks, hook); err != nil {
			return err
		}
	}
	encodedHooks, err := encodeObject(hooks)
	if err != nil {
		return err
	}
	compact, err := encodeObject(settings.with(hooksKey, encodedHooks))
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", "  "); err != nil {
		return err
	}
	if err := root.MkdirAll(claudeDirName, workspaceDirMode); err != nil {
		return err
	}
	return writeWorkspaceFile(root, filepath.Join(claudeDirName, settingsFileName), append(indented.Bytes(), '\n'))
}

type member struct {
	key   string
	value json.RawMessage
}

type object []member

func (o object) value(key string) (json.RawMessage, bool) {
	for _, entry := range o {
		if entry.key == key {
			return entry.value, true
		}
	}
	return nil, false
}

func (o object) with(key string, value json.RawMessage) object {
	for index := range o {
		if o[index].key == key {
			o[index].value = value
			return o
		}
	}
	return append(o, member{key: key, value: value})
}

func readSettings(root *os.Root) (object, error) {
	raw, err := root.ReadFile(filepath.Join(claudeDirName, settingsFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	settings, err := parseObject(raw)
	if err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return settings, nil
}

func parseObject(raw []byte) (object, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	if err := expectDelim(decoder, '{'); err != nil {
		return nil, err
	}
	var members object
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, errSettingsKey
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		members = members.with(key, value)
	}
	return members, expectDelim(decoder, '}')
}

func expectDelim(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != want {
		return errSettingsDelim
	}
	return nil
}

func settingsHooks(settings object) (object, error) {
	raw, present := settings.value(hooksKey)
	if !present || isJSONNull(raw) {
		return nil, nil
	}
	hooks, err := parseObject(raw)
	if err != nil {
		return nil, ErrSettingsHooksShape
	}
	return hooks, nil
}

func appendHookGroup(hooks object, hook contracts.Hook) (object, error) {
	if hook.Event == "" || len(hook.Command) == 0 {
		return nil, ErrWorkspaceHook
	}
	group := hookGroup(hook.Command)
	existing, err := eventGroups(hooks, hook.Event)
	if err != nil {
		return nil, err
	}
	for _, have := range existing {
		if sameGroup(have, group) {
			return hooks, nil
		}
	}
	encodedGroup, err := marshalCompact(group)
	if err != nil {
		return nil, err
	}
	encodedGroups, err := marshalCompact(append(existing, encodedGroup))
	if err != nil {
		return nil, err
	}
	return hooks.with(hook.Event, encodedGroups), nil
}

func sameGroup(have json.RawMessage, group map[string]any) bool {
	var left any
	decoder := json.NewDecoder(bytes.NewReader(have))
	decoder.UseNumber()
	if err := decoder.Decode(&left); err != nil {
		return false
	}
	leftRaw, leftErr := marshalCompact(left)
	rightRaw, rightErr := marshalCompact(group)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftRaw, rightRaw)
}

func eventGroups(hooks object, event string) ([]json.RawMessage, error) {
	raw, present := hooks.value(event)
	if !present || isJSONNull(raw) {
		return nil, nil
	}
	var groups []json.RawMessage
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrSettingsEventListing, event)
	}
	return groups, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == jsonNull
}

func marshalCompact(value any) (json.RawMessage, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))), nil
}

func encodeObject(members object) (json.RawMessage, error) {
	parts := [][]byte{[]byte("{")}
	for index, entry := range members {
		if index > 0 {
			parts = append(parts, []byte(","))
		}
		key, err := marshalCompact(entry.key)
		if err != nil {
			return nil, err
		}
		parts = append(parts, key, []byte(":"), entry.value)
	}
	parts = append(parts, []byte("}"))
	return bytes.Join(parts, nil), nil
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

func writeJSONFile(root *os.Root, relative string, value any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return writeWorkspaceFile(root, relative, buffer.Bytes())
}

func writeWorkspaceFile(root *os.Root, relative string, content []byte) error {
	if err := root.MkdirAll(filepath.Dir(relative), workspaceDirMode); err != nil {
		return err
	}
	if err := refuseNonRegular(root, relative); err != nil {
		return err
	}
	staged := relative + workspaceStagingSuffix
	if err := root.Remove(staged); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeStagedFile(root, staged, content); err != nil {
		return errors.Join(err, root.Remove(staged))
	}
	return root.Rename(staged, relative)
}

func refuseNonRegular(root *os.Root, relative string) error {
	info, err := root.Lstat(relative)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: %w", relative, ErrWorkspacePath)
	}
	return nil
}

func writeStagedFile(root *os.Root, staged string, content []byte) error {
	file, err := root.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, workspaceFileMode)
	if err != nil {
		return err
	}
	if _, err := file.Write(content); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}
