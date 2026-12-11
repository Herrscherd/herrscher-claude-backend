package claude

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	shellHookEvent  = "PreToolUse"
	shellTool       = "Bash"
	shellRuleOpen   = shellTool + "("
	shellRuleClose  = ")"
	prefixRuleEnd   = ":*"
	wildcardMarker  = "*"
	wildcardPattern = ".*"
)

type shellSettings struct{}

type shellSettingsFile struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

type shellRulesFile struct {
	Permissions struct {
		Ask  []string `json:"ask"`
		Deny []string `json:"deny"`
	} `json:"permissions"`
}

func (shellSettings) Files(projectDir, home string) []string {
	var paths []string
	if projectDir != "" {
		paths = append(paths, filepath.Join(projectDir, settingsRelative), filepath.Join(projectDir, localSettingsRelative))
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, nativeConfigDirName, settingsFileName))
	}
	return paths
}

func (shellSettings) Hooks(settings []byte) []string {
	var file shellSettingsFile
	if json.Unmarshal(settings, &file) != nil {
		return nil
	}
	var commands []string
	for _, group := range file.Hooks[shellHookEvent] {
		for _, hook := range group.Hooks {
			commands = append(commands, hook.Command)
		}
	}
	return commands
}

func (shellSettings) Governs(settings []byte, command string) bool {
	var file shellRulesFile
	if json.Unmarshal(settings, &file) != nil {
		return true
	}
	return slices.ContainsFunc(slices.Concat(file.Permissions.Ask, file.Permissions.Deny), func(rule string) bool {
		return shellRuleMatches(rule, command)
	})
}

func shellRuleMatches(rule, command string) bool {
	if rule == shellTool {
		return true
	}
	if !strings.HasPrefix(rule, shellRuleOpen) || !strings.HasSuffix(rule, shellRuleClose) {
		return false
	}
	pattern := strings.TrimSuffix(strings.TrimPrefix(rule, shellRuleOpen), shellRuleClose)
	switch {
	case strings.HasSuffix(pattern, prefixRuleEnd):
		prefix := strings.TrimSuffix(pattern, prefixRuleEnd)
		return command == prefix || strings.HasPrefix(command, prefix+" ")
	case strings.Contains(pattern, wildcardMarker):
		return wildcardMatches(pattern, command)
	}
	return command == pattern
}

func wildcardMatches(pattern, command string) bool {
	parts := strings.Split(pattern, wildcardMarker)
	for index, part := range parts {
		parts[index] = regexp.QuoteMeta(part)
	}
	expression := regexp.MustCompile("^" + strings.Join(parts, wildcardPattern) + "$")
	return expression.MatchString(command)
}
