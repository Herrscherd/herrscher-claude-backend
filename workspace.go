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
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	mcpConfigFileName      = ".mcp.json"
	claudeDirName          = ".claude"
	settingsFileName       = "settings.json"
	localSettingsFileName  = "settings.local.json"
	instructionsFileName   = "CLAUDE.md"
	userNotesFileName      = "USER.md"
	userNotesImport        = "@" + userNotesFileName
	mcpServersKey          = "mcpServers"
	managedServersKey      = "enabledMcpjsonServers"
	hooksKey               = "hooks"
	typeKey                = "type"
	commandKey             = "command"
	timeoutKey             = "timeout"
	hookCommandKind        = "command"
	hookMatchAll           = "*"
	stdioTransportName     = "stdio"
	httpTransportName      = "http"
	selfToolsServer        = "herrscher"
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
	// ErrSettingsEnabledList reports a settings file whose enabled MCP servers value is not a list of names.
	ErrSettingsEnabledList = errors.New("claude settings enabled MCP servers must be a list of names")
	// ErrWorkspacePath reports a workspace file that is not a regular file, such as a link or a folder.
	ErrWorkspacePath    = errors.New("workspace file is not a regular file")
	errSettingsKey      = errors.New("claude settings object key is not a string")
	errSettingsDelim    = errors.New("claude settings is not a JSON object")
	errSettingsConflict = errors.New("claude settings already sets a key to a value the settings model does not")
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
	if err := writeWorkspaceFiles(root, workspace); err != nil {
		return errors.Join(err, root.Close())
	}
	return root.Close()
}

func writeWorkspaceFiles(root *os.Root, workspace contracts.Workspace) error {
	if err := writeMCPConfig(root, workspace); err != nil {
		return fmt.Errorf("mcp config: %w", err)
	}
	if err := writeSettings(root, workspace); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if err := writeLocalSettings(root, workspace); err != nil {
		return fmt.Errorf("local settings: %w", err)
	}
	if err := writeInstructions(root, workspace.Instructions); err != nil {
		return fmt.Errorf("instructions: %w", err)
	}
	return nil
}

type mcpDocument struct {
	MCPServers map[string]mcpEntry `json:"mcpServers"`
}

type mcpEntry struct {
	Type    string            `json:"type,omitempty"`
	URL     string            `json:"url,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

func writeMCPConfig(root *os.Root, workspace contracts.Workspace) error {
	servers := make(map[string]mcpEntry, len(workspace.Servers))
	for idx := range workspace.Servers {
		server := &workspace.Servers[idx]
		if server.Disabled || server.OAuth {
			continue
		}
		entry, err := mcpEntryOf(server)
		if err != nil {
			return err
		}
		servers[server.Name] = entry
	}
	return writeJSONFile(root, mcpConfigFileName, mcpDocument{MCPServers: servers})
}

func mcpEntryOf(server *contracts.MCPServer) (mcpEntry, error) {
	switch {
	case server.Command != "":
		return mcpEntry{Type: stdioTransportName, Command: server.Command, Args: server.Args, Env: server.Env}, nil
	case server.URL != "":
		return mcpEntry{Type: httpTransportName, URL: server.URL, Env: server.Env, Headers: server.Headers}, nil
	default:
		return mcpEntry{}, fmt.Errorf("%w: %s", ErrWorkspaceServer, server.Name)
	}
}

func enabledServerNames(servers []contracts.MCPServer) []string {
	names := make([]string, 0, len(servers))
	for idx := range servers {
		if !servers[idx].Disabled {
			names = append(names, servers[idx].Name)
		}
	}
	slices.Sort(names)
	return names
}

func hasEnabledServer(servers []contracts.MCPServer, name string) bool {
	return slices.Contains(enabledServerNames(servers), name)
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

func readObjectFile(root *os.Root, relative string) (object, error) {
	raw, err := root.ReadFile(relative)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	settings, err := parseObject(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", relative, err)
	}
	return settings, nil
}

func writeObjectFile(root *os.Root, relative string, settings object) error {
	compact, err := encodeObject(settings)
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", "  "); err != nil {
		return err
	}
	return writeWorkspaceFile(root, relative, append(indented.Bytes(), '\n'))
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

func marshalCompact(value any) (json.RawMessage, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))), nil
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

func shellJoin(argv []string) string {
	words := []string{quotedWord(argv[0])}
	for _, arg := range argv[1:] {
		words = append(words, shellWord(arg))
	}
	return strings.Join(words, " ")
}

func shellWord(arg string) string {
	if isShellSafe(arg) {
		return arg
	}
	return quotedWord(arg)
}

func quotedWord(arg string) string {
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
