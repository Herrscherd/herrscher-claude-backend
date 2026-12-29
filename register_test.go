package claude

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func backendPlugin(t *testing.T) plugin.Plugin {
	t.Helper()
	backends := plugin.Default.Backends()
	for i := range backends {
		if backends[i].Manifest.Kind == "claude" {
			return backends[i]
		}
	}
	t.Fatal("claude backend did not self-register into plugin.Default")
	return plugin.Plugin{}
}

func envSetting(t *testing.T) contracts.Setting {
	t.Helper()
	declared := backendPlugin(t)
	for index := range declared.Manifest.Config {
		if declared.Manifest.Config[index].Key == "env" {
			return declared.Manifest.Config[index]
		}
	}
	t.Fatal(`the manifest declares no "env" setting: the host cannot inject gateway credentials`)
	return contracts.Setting{}
}

func TestFactoryCarriesEnvSettingToTheChild(t *testing.T) {
	p := backendPlugin(t)
	if p.Backend == nil {
		t.Fatal("registered claude plugin has a nil backend factory")
	}
	setting := backend.EncodeEnvSetting(map[string]string{"HERRSCHER_ENV_PROBE": "injected"})

	b, err := p.Backend(context.Background(), contracts.PluginConfig{Settings: map[string]string{
		"kind": "oneshot",
		"cmd":  "sh -c env",
		"env":  setting,
	}})
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	out, err := respondWithin(context.Background(), t, b, contracts.Prompt{Content: "x"}, nil)
	if err != nil {
		t.Fatalf("Respond: %v (output %q)", err, out)
	}
	if !strings.Contains(out, "HERRSCHER_ENV_PROBE=injected") {
		t.Fatalf("the \"env\" setting never reached the child environment:\n%s", out)
	}
}

func TestEnvSettingCannotLeakTheDaemonEnvironment(t *testing.T) {
	s := envSetting(t)
	if s.Env != "" {
		t.Errorf(`the "env" setting is bound to %q; it must never be readable from the daemon environment`, s.Env)
	}
	if s.Default != "" {
		t.Errorf(`the "env" setting has default %q; a default would inject environment into every session`, s.Default)
	}
}

func TestSelfRegisteredAsBackend(t *testing.T) {
	for _, p := range plugin.Default.Backends() {
		if p.Manifest.Kind == "claude" {
			if p.Backend == nil {
				t.Fatal("registered claude plugin has a nil backend factory")
			}
			return
		}
	}
	t.Fatal("claude backend did not self-register into plugin.Default")
}

func TestDeclaresPerToolCallGateGrain(t *testing.T) {
	for _, p := range plugin.Default.Backends() {
		if p.Manifest.Kind != "claude" {
			continue
		}
		if p.Manifest.Capabilities.Gate != contracts.GrainTool {
			t.Fatalf("gate = %q, want tool", p.Manifest.Capabilities.Gate)
		}
		return
	}
	t.Fatal("claude backend did not self-register into plugin.Default")
}

func TestManifestDeclaresDisplayIdentity(t *testing.T) {
	for _, p := range plugin.Default.Backends() {
		if p.Manifest.Kind != "claude" {
			continue
		}
		if p.Manifest.DisplayName != "Claude Code" || p.Manifest.Logo != "claude" {
			t.Fatalf("display identity = %q/%q, want Claude Code/claude", p.Manifest.DisplayName, p.Manifest.Logo)
		}
		return
	}
	t.Fatal("claude did not self-register into plugin.Default")
}

func TestFactoryPassesTheLibraryRootToTheStreamArgv(t *testing.T) {
	p := backendPlugin(t)
	b, err := p.Backend(context.Background(), contracts.PluginConfig{Settings: map[string]string{
		"kind":         "stream",
		"cmd":          "claude",
		"library-root": "/state/skill-library/projected",
	}})
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	responder, ok := b.(*streamResponder)
	if !ok {
		t.Fatalf("backend %T, want a stream responder", b)
	}
	want := []string{"claude", "--add-dir", "/state/skill-library/projected"}
	if strings.Join(responder.base, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("base %q, want %q: the library-root setting never reached the CLI", responder.base, want)
	}
}

func TestLibraryRootSettingHasNoEnvironmentBinding(t *testing.T) {
	declared := backendPlugin(t)
	for _, setting := range declared.Manifest.Config {
		if setting.Key != "library-root" {
			continue
		}
		if setting.Env != "" || setting.Default != "" {
			t.Fatalf(`the "library-root" setting is bound to %q with default %q; the host alone sets it per session`, setting.Env, setting.Default)
		}
		return
	}
	t.Fatal(`the manifest declares no "library-root" setting`)
}
