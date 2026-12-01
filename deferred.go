package claude

import "maps"

const (
	envEnableToolSearch = "ENABLE_TOOL_SEARCH"
	toolSearchAuto      = "auto"
)

func withDeferredToolSearch(env map[string]string, enabled bool) map[string]string {
	if !enabled {
		return env
	}
	if _, explicit := env[envEnableToolSearch]; explicit {
		return env
	}
	merged := make(map[string]string, len(env)+1)
	maps.Copy(merged, env)
	merged[envEnableToolSearch] = toolSearchAuto
	return merged
}
