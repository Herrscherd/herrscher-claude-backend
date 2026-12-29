package claude

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	setupFieldKey  = "key"
	setupKeyPrefix = "claude.setup."
)

//go:embed setup
var setupFiles embed.FS

func setupDeclaration() *plugin.SetupDeclaration {
	return &plugin.SetupDeclaration{
		Module:      "github.com/Herrscherd/herrscher-claude-backend",
		About:       setupKeyPrefix + "about",
		Recommended: true,
		Trial:       func(prompt string) []string { return []string{backendKind, "-p", prompt} },
		Screen: &plugin.SetupScreen{
			Title: setupKeyPrefix + "question",
			Modes: []plugin.SetupMode{
				{
					Form:  backend.LoginBrowser,
					Label: setupKeyPrefix + "subscription",
					Hint:  setupKeyPrefix + "subscription_hint",
					Check: plugin.SetupCheck{Background: true, Run: checkSetupLogin},
				},
				{
					Form:   backend.LoginKey,
					Fields: []plugin.SetupField{{Key: setupFieldKey, Env: envAnthropicKey, Hint: setupKeyPrefix + "key_hint", Secret: true, Required: true}},
					Check:  plugin.SetupCheck{Reads: []string{setupFieldKey}, Background: true, Run: checkSetupKey},
				},
			},
		},
	}
}

func checkSetupLogin(ctx context.Context, probe plugin.SetupProbe) plugin.SetupResult {
	out, err := probe.Command(ctx, "", backendKind, "auth", "status", "--json")
	if errors.Is(err, exec.ErrNotFound) {
		return plugin.SetupResult{State: plugin.SetupCommandMissing, Name: backendKind}
	}
	var status authStatus
	if jsonErr := json.Unmarshal(out, &status); jsonErr != nil {
		if err != nil {
			return plugin.SetupResult{Err: err}
		}
		return plugin.SetupResult{Err: jsonErr}
	}
	if !status.LoggedIn {
		return plugin.SetupResult{State: plugin.SetupSignedOut}
	}
	plan := status.SubscriptionType
	if plan == "" {
		plan = status.AuthMethod
	}
	return plugin.SetupResult{State: plugin.SetupSignedIn, Name: plan}
}

func checkSetupKey(ctx context.Context, probe plugin.SetupProbe) plugin.SetupResult {
	key := probe.Values[setupFieldKey]
	if strings.TrimSpace(key) == "" {
		return plugin.SetupResult{State: plugin.SetupKeyEmpty}
	}
	header := http.Header{"X-Api-Key": {key}, apiVersionHeader: {anthropicVersion}}
	status, err := probe.GetJSON(ctx, anthropicBaseURL+"/v1/models", header, nil)
	switch {
	case err != nil:
		return plugin.SetupResult{Err: err}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return plugin.SetupResult{State: plugin.SetupKeyRefused}
	case status != http.StatusOK:
		return plugin.SetupResult{Err: plugin.ErrSetupStatus}
	}
	return plugin.SetupResult{State: plugin.SetupKeyAccepted}
}
