package claude

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	"github.com/Herrscherd/herrscher-backend-kit/health"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	nativeLoginCommand  = "claude auth login"
	profileLoginCommand = "herrscher account add claude "
	probePrompt         = "Reply with the single word ok."
	reasonTimeout       = "timeout"
	reasonCLINotFound   = "claude cli not found"
	reasonUnreadable    = "unreadable claude output"
	reasonTurnFailed    = "turn failed"
	reasonHTTPPrefix    = "http "
	usageLimitReached   = "usage_limit_reached"
)

func probeEnvNames() []string {
	return []string{
		"HOME",
		"PATH",
		envClaudeConfigDir,
		envAnthropicKey,
		envAnthropicBaseURL,
		legacyAnthropicAuthVar,
		oauthEnvName,
	}
}

type probeTurn struct {
	IsError        bool   `json:"is_error"`
	APIErrorStatus int    `json:"api_error_status"`
	APIError       string `json:"api_error"`
}

func probe(ctx context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
	report := probeStatus(ctx, access)
	report.Version = cliVersion(ctx, probeEnv(probeGetenv(access)), probeBinary(access.Config))
	return report
}

func cliVersion(ctx context.Context, env []string, binary string) string {
	output, err := child.Command{Argv: []string{binary, "--version"}, Env: env}.Capture(ctx, "", child.CaptureLimit)
	if err != nil {
		return ""
	}
	return health.Version(output.Stdout)
}

func probeStatus(ctx context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
	started := time.Now()
	binary := probeBinary(access.Config)
	env := probeEnv(probeGetenv(access))
	var status authStatus
	if report, ok := runProbeCommand(ctx, env, &status, binary, "auth", "status"); !ok {
		return report
	}
	if !status.LoggedIn {
		return contracts.ProbeReport{
			State:  contracts.HealthOff,
			Detail: contracts.Notice{Code: contracts.CodeHealthNotLoggedIn},
			Remedy: loginRemedy(access.Account),
		}
	}
	if access.Deep {
		var turn probeTurn
		if report, ok := runProbeCommand(ctx, env, &turn, binary, deepProbeArgs(access.CheapestModel)...); !ok {
			return report
		}
		if turn.IsError {
			return failedTurnReport(turn, access.Account)
		}
	}
	report := health.Connected()
	report.Latency = time.Since(started)
	return report
}

func probeBinary(config contracts.PluginConfig) string {
	return streamBase(strings.Fields(config.Get("cmd")))[0]
}

func probeEnv(getenv func(string) string) []string {
	names := probeEnvNames()
	base := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
	overrides := make(map[string]string, len(names))
	for _, name := range names {
		if value := getenv(name); value != "" {
			overrides[name] = value
		}
	}
	return spawnEnv(base, overrides)
}

func loginRemedy(account contracts.ProfileName) contracts.Notice {
	command := nativeLoginCommand
	if account != "" {
		command = profileLoginCommand + string(account)
	}
	return contracts.Notice{Code: contracts.CodeHealthRemedyRun, Args: []contracts.Arg{contracts.Text("Command", command)}}
}

func deepProbeArgs(model string) []string {
	args := []string{
		"-p", probePrompt,
		"--output-format", "json",
		"--tools", "",
		"--strict-mcp-config",
		"--no-session-persistence",
	}
	if model == "" {
		return args
	}
	return append(args, "--model", model)
}

func runProbeCommand(ctx context.Context, env []string, into any, binary string, args ...string) (contracts.ProbeReport, bool) {
	output, runErr := child.Command{Argv: append([]string{binary}, args...), Env: env}.Capture(ctx, "", child.CaptureLimit)
	if ctx.Err() != nil {
		return health.Unreachable(contracts.HealthDegraded, reasonTimeout), false
	}
	if errors.Is(runErr, exec.ErrNotFound) || errors.Is(runErr, fs.ErrNotExist) {
		return health.Unreachable(contracts.HealthDown, reasonCLINotFound), false
	}
	if err := json.Unmarshal([]byte(output.Stdout), into); err != nil {
		return health.Unreachable(contracts.HealthDown, reasonUnreadable), false
	}
	return contracts.ProbeReport{}, true
}

func failedTurnReport(turn probeTurn, account contracts.ProfileName) contracts.ProbeReport {
	switch {
	case turn.APIErrorStatus == http.StatusTooManyRequests || turn.APIError == usageLimitReached:
		return contracts.ProbeReport{State: contracts.HealthDegraded, Detail: contracts.Notice{Code: contracts.CodeHealthRateLimited}}
	case turn.APIErrorStatus == http.StatusUnauthorized || turn.APIErrorStatus == http.StatusForbidden:
		return contracts.ProbeReport{State: contracts.HealthDown, Detail: contracts.Notice{Code: contracts.CodeHealthCredentialsRefused}, Remedy: loginRemedy(account)}
	case turn.APIErrorStatus >= http.StatusInternalServerError:
		return health.Unreachable(contracts.HealthDegraded, reasonHTTPPrefix+strconv.Itoa(turn.APIErrorStatus))
	case turn.APIErrorStatus > 0:
		return health.Unreachable(contracts.HealthDown, reasonHTTPPrefix+strconv.Itoa(turn.APIErrorStatus))
	}
	return health.Unreachable(contracts.HealthDown, reasonTurnFailed)
}
