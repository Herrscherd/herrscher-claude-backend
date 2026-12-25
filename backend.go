// Package claude runs the claude CLI, in stream-json or one-shot mode, as a herrscher backend.
package claude

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const outputGrace = time.Second

var (
	// ErrGatewayPairIncomplete reports a gateway base URL injected without its API key.
	ErrGatewayPairIncomplete = newCatalogError(i18n.English, keyGatewayPairIncomplete, nil)
	// ErrOneshotNeedsCmd reports a oneshot backend configured without a command.
	ErrOneshotNeedsCmd = errors.New("oneshot backend requires a non-empty Cmd")
)

// Config configures a Claude backend. Kind selects the response strategy:
//
//	"stream": one persistent claude stream-json process (default)
//	"oneshot": run Cmd fresh per message
//
// When Kind is empty it is resolved from Stream (the legacy toggle): true →
// stream, false → oneshot.
type Config struct {
	Kind   string
	Stream bool
	Cmd    string
	Model  string
	Dir    string

	ResumeID string

	// Env is injected into the child process's environment at every spawn. It
	// carries gateway credentials and is NEVER persisted or logged: that is
	// what distinguishes it from Cmd, which ends up in state.json and in `ps`.
	Env map[string]string

	SkillRoot string

	LibraryRoot string
}

func resolveBackend(kind string, stream bool) string {
	if kind != "" {
		return kind
	}
	if stream {
		return "stream"
	}
	return "oneshot"
}

func checkGatewayPair(env map[string]string) error {
	if env[envAnthropicBaseURL] == "" {
		return nil
	}
	if strings.TrimSpace(env[envAnthropicKey]) == "" {
		return fmt.Errorf("%w: %s is set without %s", ErrGatewayPairIncomplete, envAnthropicBaseURL, envAnthropicKey)
	}
	return nil
}

const legacyAnthropicAuthVar = "ANTHROPIC_AUTH_TOKEN"

func oauthShadowedNames() []string {
	return []string{envAnthropicKey, legacyAnthropicAuthVar, envClaudeConfigDir}
}

func oauthInjected(env map[string]string) bool {
	return strings.TrimSpace(env[oauthEnvName]) != ""
}

func withoutShadowedVars(base []string) []string {
	shadowed := oauthShadowedNames()
	return slices.DeleteFunc(slices.Clone(base), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(shadowed, name)
	})
}

func withoutShadowedKeys(env map[string]string) map[string]string {
	shadowed := oauthShadowedNames()
	kept := make(map[string]string, len(env))
	for name, value := range env {
		if !slices.Contains(shadowed, name) {
			kept[name] = value
		}
	}
	return kept
}

func withoutApprovalSocket(base []string) []string {
	prefix := approvalsock.EnvApprovalSocket + "="
	kept := make([]string, 0, len(base))
	for _, entry := range base {
		if !strings.HasPrefix(entry, prefix) {
			kept = append(kept, entry)
		}
	}
	return kept
}

func spawnEnv(base []string, env map[string]string) []string {
	if oauthInjected(env) {
		base = withoutShadowedVars(base)
		env = withoutShadowedKeys(env)
	}
	merged := contracts.MergeEnv(withoutApprovalSocket(base), env)
	if env[envAnthropicBaseURL] == "" {
		return merged
	}
	scrubbed := make([]string, 0, len(merged))
	for _, entry := range merged {
		if strings.HasPrefix(entry, legacyAnthropicAuthVar+"=") {
			continue
		}
		scrubbed = append(scrubbed, entry)
	}
	return scrubbed
}

// NewBackend builds the configured backend. It resolves the kind (from
// Kind/Stream) and returns an error if the oneshot kind has an empty Cmd, or
// if the injected environment carries a gateway base URL with no token.
func NewBackend(ctx context.Context, cfg Config) (contracts.Backend, error) {
	if err := checkGatewayPair(cfg.Env); err != nil {
		return nil, err
	}
	switch resolveBackend(cfg.Kind, cfg.Stream) {
	case "oneshot":
		if strings.TrimSpace(cfg.Cmd) == "" {
			return nil, ErrOneshotNeedsCmd
		}
		cmdStr, env := cfg.Cmd, cfg.Env
		return &oneShotResponder{run: func(ctx context.Context, p contracts.Prompt) (string, error) {
			return runOneShot(ctx, cmdStr, env, p)
		}}, nil
	default:
		return newStreamResponder(ctx, configuredStreamArgv(cfg), cfg.Model, cfg.ResumeID, cfg.Dir, cfg.Env), nil
	}
}

func configuredStreamArgv(cfg Config) []string {
	return withMCPConfig(withAddDirs(streamBase(strings.Fields(cfg.Cmd)), cfg.SkillRoot, cfg.LibraryRoot), cfg.Env)
}

func runCmd(ctx context.Context, cmdStr string, env map[string]string, prompt contracts.Prompt) (string, error) {
	fields := withMCPConfig(strings.Fields(cmdStr), env)
	cmd := child.Command{Argv: fields, Env: spawnEnv(os.Environ(), env)}.Cmd(ctx)
	cmd.WaitDelay = outputGrace
	cmd.Stdin = strings.NewReader(turnContent(prompt))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := runWithoutLeftovers(cmd); err != nil {
		return out.String(), fmt.Errorf("oneshot backend %q: %w", fields[0], err)
	}
	return out.String(), nil
}

func runWithoutLeftovers(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	waitErr := cmd.Wait()
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		waitErr = nil
	}
	return errors.Join(waitErr, cmd.Cancel())
}
