package claude

import (
	"slices"
	"testing"
)

func TestStreamArgvNeverLoadsAnMCPConfigFromTheEnvironment(t *testing.T) {
	cfg := Config{Cmd: "claude -p --model sonnet", Env: map[string]string{"HERRSCHER_MCP_CONFIG": "/state/mcp.json"}}
	want := []string{"claude", "--model", "sonnet"}
	if got := configuredStreamArgv(cfg); !slices.Equal(got, want) {
		t.Fatalf("stream argv = %q, want %q", got, want)
	}
}
