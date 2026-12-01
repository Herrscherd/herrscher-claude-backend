package claude

import (
	"context"
	"maps"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDeferredToolSearchIsOffWhenTheSettingIsOff(t *testing.T) {
	t.Parallel()
	if got := withDeferredToolSearch(nil, false); len(got) != 0 {
		t.Fatalf("setting off wrote %v, want nothing", got)
	}
	env := map[string]string{"FOO": "bar"}
	if got := withDeferredToolSearch(env, false); !maps.Equal(got, map[string]string{"FOO": "bar"}) {
		t.Fatalf("setting off changed the environment to %v", got)
	}
}

func TestDeferredToolSearchSetsAutoWhenTheSettingIsOn(t *testing.T) {
	t.Parallel()
	got := withDeferredToolSearch(map[string]string{"FOO": "bar"}, true)
	if got[envEnableToolSearch] != toolSearchAuto {
		t.Fatalf("ENABLE_TOOL_SEARCH = %q, want %q", got[envEnableToolSearch], toolSearchAuto)
	}
	if got["FOO"] != "bar" {
		t.Fatalf("existing entry lost: %v", got)
	}
}

func TestDeferredToolSearchKeepsAnExplicitValue(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"false", "true", "auto:3", ""} {
		env := map[string]string{envEnableToolSearch: value}
		if got := withDeferredToolSearch(env, true)[envEnableToolSearch]; got != value {
			t.Fatalf("explicit %q overwritten by %q", value, got)
		}
	}
}

func TestDeferredToolSearchLeavesTheCallerMapAlone(t *testing.T) {
	t.Parallel()
	env := map[string]string{"FOO": "bar"}
	withDeferredToolSearch(env, true)
	if _, touched := env[envEnableToolSearch]; touched || len(env) != 1 {
		t.Fatalf("caller map changed to %v", env)
	}
}

func TestNewBackendHandsTheSettingToTheStreamSession(t *testing.T) {
	t.Parallel()
	backend, err := NewBackend(context.Background(), Config{Kind: "stream", Cmd: "claude", DeferredTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if env := streamResponderOf(t, backend).env; env[envEnableToolSearch] != toolSearchAuto {
		t.Fatalf("stream session env = %v, want ENABLE_TOOL_SEARCH=auto", env)
	}
}

func TestNewBackendWithTheSettingOffPassesNoToolSearch(t *testing.T) {
	t.Parallel()
	backend, err := NewBackend(context.Background(), Config{Kind: "stream", Cmd: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if _, set := streamResponderOf(t, backend).env[envEnableToolSearch]; set {
		t.Fatalf("ENABLE_TOOL_SEARCH set while the setting is off")
	}
}

func TestClaudeRegistrationAnnouncesDeferredTools(t *testing.T) {
	t.Parallel()
	plugin := claudePlugin(t)
	if !plugin.Manifest.Capabilities.DeferredTools {
		t.Fatalf("claude manifest does not announce DeferredTools")
	}
	if setting := settingNamed(t, plugin, "deferred-tools"); setting.Default != "" {
		t.Fatalf("deferred-tools default = %q, want off", setting.Default)
	}
}

func TestClaudeRegistrationTurnsTheSettingIntoDeferredTools(t *testing.T) {
	t.Parallel()
	plugin := claudePlugin(t)
	on := contracts.PluginConfig{Settings: map[string]string{"cmd": "claude", "deferred-tools": "true"}}
	backend, err := plugin.Backend(context.Background(), on)
	if err != nil {
		t.Fatal(err)
	}
	if streamResponderOf(t, backend).env[envEnableToolSearch] != toolSearchAuto {
		t.Fatalf("deferred-tools=true did not reach the stream session")
	}
	off := contracts.PluginConfig{Settings: map[string]string{"cmd": "claude"}}
	backend, err = plugin.Backend(context.Background(), off)
	if err != nil {
		t.Fatal(err)
	}
	if _, set := streamResponderOf(t, backend).env[envEnableToolSearch]; set {
		t.Fatalf("no setting still enabled ENABLE_TOOL_SEARCH")
	}
}

func streamResponderOf(t *testing.T, backend contracts.Backend) *streamResponder {
	t.Helper()
	responder, ok := backend.(*streamResponder)
	if !ok {
		t.Fatalf("backend is %T, want *streamResponder", backend)
	}
	return responder
}

func claudePlugin(t *testing.T) contracts.Plugin {
	t.Helper()
	plugins := contracts.Default.Backends()
	for i := range plugins {
		if plugins[i].Manifest.Kind == backendKind {
			return plugins[i]
		}
	}
	t.Fatalf("claude backend is not registered")
	return contracts.Plugin{}
}

func settingNamed(t *testing.T, plugin contracts.Plugin, key string) contracts.Setting {
	t.Helper()
	for _, setting := range plugin.Manifest.Config {
		if setting.Key == key {
			return setting
		}
	}
	t.Fatalf("claude manifest has no %q setting", key)
	return contracts.Setting{}
}
