package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	settingsRelative      = claudeDirName + "/" + settingsFileName
	localSettingsRelative = claudeDirName + "/" + localSettingsFileName
)

func writeSettings(root *os.Root, workspace contracts.Workspace) error {
	template, err := parseObject(workspace.Settings)
	if err != nil {
		return fmt.Errorf("settings model: %w", err)
	}
	servers := approvedServerNames(workspace)
	hooks := sharedHooks(workspace)
	if len(template) == 0 && len(hooks) == 0 && len(servers) == 0 {
		return nil
	}
	settings, err := readObjectFile(root, settingsRelative)
	if err != nil {
		return err
	}
	if settings, err = mergeTemplate(settings, template); err != nil {
		return err
	}
	if len(servers) > 0 {
		encoded, encodeErr := marshalCompact(servers)
		if encodeErr != nil {
			return encodeErr
		}
		settings = settings.with(managedServersKey, encoded)
	}
	if len(hooks) > 0 {
		if settings, err = withHookGroups(settings, hooks); err != nil {
			return err
		}
	}
	return writeObjectFile(root, settingsRelative, settings)
}

func approvedServerNames(workspace contracts.Workspace) []string {
	offered := slices.DeleteFunc(slices.Clone(workspace.Servers), func(server contracts.MCPServer) bool {
		return server.Name == selfToolsServer || workspace.Agent == "" && server.OAuth
	})
	return enabledServerNames(offered)
}

func sharedHooks(workspace contracts.Workspace) []contracts.Hook {
	if workspace.Agent == "" {
		return nil
	}
	return workspace.Hooks
}

func machineHooks(workspace contracts.Workspace) []contracts.Hook {
	if workspace.Agent == "" {
		return workspace.Hooks
	}
	return nil
}

func withHookGroups(settings object, hooks []contracts.Hook) (object, error) {
	current, err := settingsHooks(settings)
	if err != nil {
		return nil, err
	}
	for _, hook := range hooks {
		if current, err = appendHookGroup(current, hook); err != nil {
			return nil, err
		}
	}
	encodedHooks, err := encodeObject(current)
	if err != nil {
		return nil, err
	}
	return settings.with(hooksKey, encodedHooks), nil
}

func writeLocalSettings(root *os.Root, workspace contracts.Workspace) error {
	hooks := machineHooks(workspace)
	selfTools := hasEnabledServer(workspace.Servers, selfToolsServer)
	if !selfTools && len(hooks) == 0 {
		return nil
	}
	settings, err := readObjectFile(root, localSettingsRelative)
	if err != nil {
		return err
	}
	if selfTools {
		if settings, err = withSelfToolsEnabled(settings); err != nil {
			return err
		}
	}
	if len(hooks) > 0 {
		if settings, err = withHookGroups(settings, hooks); err != nil {
			return err
		}
	}
	return writeObjectFile(root, localSettingsRelative, settings)
}

func withSelfToolsEnabled(settings object) (object, error) {
	enabled, err := enabledServerList(settings)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(enabled, selfToolsServer) {
		enabled = append(enabled, selfToolsServer)
	}
	encoded, err := marshalCompact(enabled)
	if err != nil {
		return nil, err
	}
	return settings.with(managedServersKey, encoded), nil
}

func enabledServerList(settings object) ([]string, error) {
	raw, present := settings.value(managedServersKey)
	if !present || isJSONNull(raw) {
		return nil, nil
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, ErrSettingsEnabledList
	}
	return names, nil
}

func mergeTemplate(target, template object) (object, error) {
	for _, entry := range template {
		have, present := target.value(entry.key)
		if !present {
			target = target.with(entry.key, entry.value)
			continue
		}
		merged, err := mergeValue(have, entry.value, entry.key)
		if err != nil {
			return nil, err
		}
		target = target.with(entry.key, merged)
	}
	return target, nil
}

func mergeValue(have, want json.RawMessage, key string) (json.RawMessage, error) {
	switch {
	case sameJSON(have, want):
		return have, nil
	case isArrayValue(have) && isArrayValue(want):
		return unionArrays(have, want)
	case isObjectValue(have) && isObjectValue(want):
		return mergeObjects(have, want, key)
	default:
		return nil, fmt.Errorf("%w: %s", errSettingsConflict, key)
	}
}

func mergeObjects(have, want json.RawMessage, key string) (json.RawMessage, error) {
	target, err := parseObject(have)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", key, err)
	}
	template, err := parseObject(want)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", key, err)
	}
	merged, err := mergeTemplate(target, template)
	if err != nil {
		return nil, err
	}
	return encodeObject(merged)
}

func unionArrays(have, want json.RawMessage) (json.RawMessage, error) {
	var items, extra []json.RawMessage
	if err := json.Unmarshal(have, &items); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(want, &extra); err != nil {
		return nil, err
	}
	for _, item := range extra {
		if !containsJSON(items, item) {
			items = append(items, item)
		}
	}
	return marshalCompact(items)
}

func containsJSON(list []json.RawMessage, value json.RawMessage) bool {
	for _, item := range list {
		if sameJSON(item, value) {
			return true
		}
	}
	return false
}

func sameJSON(left, right []byte) bool {
	var compactLeft, compactRight bytes.Buffer
	if json.Compact(&compactLeft, left) != nil || json.Compact(&compactRight, right) != nil {
		return false
	}
	return bytes.Equal(compactLeft.Bytes(), compactRight.Bytes())
}

func isArrayValue(raw json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(raw), []byte("["))
}

func isObjectValue(raw json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{"))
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
	group, err := marshalCompact(hookGroupOf(hook))
	if err != nil {
		return nil, err
	}
	existing, err := eventGroups(hooks, hook.Event)
	if err != nil {
		return nil, err
	}
	if containsJSON(existing, group) {
		return hooks, nil
	}
	encodedGroups, err := marshalCompact(append(existing, group))
	if err != nil {
		return nil, err
	}
	return hooks.with(hook.Event, encodedGroups), nil
}

func hookGroupOf(hook contracts.Hook) map[string]any {
	handler := map[string]any{typeKey: hookCommandKind, commandKey: workspace.ShellCommand(hook.Command)}
	if hook.Timeout > 0 {
		handler[timeoutKey] = wholeSeconds(hook.Timeout)
	}
	return map[string]any{"matcher": hookMatchAll, hooksKey: []any{handler}}
}

func wholeSeconds(wait time.Duration) int64 {
	return int64((wait + time.Second - 1) / time.Second)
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
