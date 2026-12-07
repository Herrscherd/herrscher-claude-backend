package claude

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestStreamArgvLoadsTheSessionMCPConfigWhenOneIsHanded(t *testing.T) {
	cfg := Config{Cmd: "claude -p --model sonnet", Env: map[string]string{contracts.EnvMCPConfig: "/state/sessions/s1/mcp.json"}}
	want := []string{"claude", "--model", "sonnet", "--mcp-config", "/state/sessions/s1/mcp.json"}
	if got := configuredStreamArgv(cfg); !slices.Equal(got, want) {
		t.Fatalf("stream argv = %q, want %q", got, want)
	}
}

func TestStreamArgvAddsNoMCPFlagWithoutAConfigPath(t *testing.T) {
	cfg := Config{Cmd: "claude -p --model sonnet", Env: map[string]string{contracts.EnvAnthropicAPIKey: "k"}}
	want := []string{"claude", "--model", "sonnet"}
	if got := configuredStreamArgv(cfg); !slices.Equal(got, want) {
		t.Fatalf("stream argv = %q, want %q", got, want)
	}
}

func TestOneshotCommandLoadsTheSessionMCPConfigBeforeThePrompt(t *testing.T) {
	fields := withMCPConfig(strings.Fields("claude -p"), map[string]string{contracts.EnvMCPConfig: "/state/mcp.json"})
	want := []string{"claude", "-p", "--mcp-config", "/state/mcp.json"}
	if !slices.Equal(fields, want) {
		t.Fatalf("oneshot fields = %q, want %q", fields, want)
	}
}

func TestWithMCPConfigDoesNotAliasTheBaseArgv(t *testing.T) {
	base := make([]string, 2, 8)
	base[0], base[1] = "claude", "-p"
	_ = withMCPConfig(base, map[string]string{contracts.EnvMCPConfig: "/state/mcp.json"})
	if len(base) != 2 || cap(base) != 8 {
		t.Fatalf("base argv changed to %q", base)
	}
}
