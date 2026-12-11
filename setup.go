package claude

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os/exec"
	"path"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	setupFieldKey  = "key"
	setupKeyPrefix = "claude.setup."
)

//go:embed setup
var setupFiles embed.FS

type setupCatalog struct{}

func (setupCatalog) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	file, err := setupFiles.Open(path.Join("setup", name))
	if err != nil {
		return nil, fmt.Errorf("setup catalog: %w", err)
	}
	return file, nil
}

func setupDeclaration() *contracts.SetupDeclaration {
	return &contracts.SetupDeclaration{
		Module:      "github.com/Herrscherd/herrscher-claude-backend",
		About:       setupKeyPrefix + "about",
		Recommended: true,
		Trial:       func(prompt string) []string { return []string{backendKind, "-p", prompt} },
		Screen: &contracts.SetupScreen{
			Title: setupKeyPrefix + "question",
			Modes: []contracts.SetupMode{
				{
					Form:  contracts.LoginBrowser,
					Label: setupKeyPrefix + "subscription",
					Hint:  setupKeyPrefix + "subscription_hint",
					Check: contracts.SetupCheck{Background: true, Run: checkSetupLogin},
				},
				{
					Form:   contracts.LoginKey,
					Fields: []contracts.SetupField{{Key: setupFieldKey, Env: envAnthropicKey, Hint: setupKeyPrefix + "key_hint", Secret: true, Required: true}},
					Check:  contracts.SetupCheck{Reads: []string{setupFieldKey}, Background: true, Run: checkSetupKey},
				},
			},
		},
	}
}

type setupLogin struct {
	AuthMethod       string `json:"authMethod"`
	SubscriptionType string `json:"subscriptionType"`
	LoggedIn         bool   `json:"loggedIn"`
}

func checkSetupLogin(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	out, err := probe.Command(ctx, "", backendKind, "auth", "status", "--json")
	if errors.Is(err, exec.ErrNotFound) {
		return contracts.SetupResult{State: contracts.SetupCommandMissing, Name: backendKind}
	}
	var status setupLogin
	if jsonErr := json.Unmarshal(out, &status); jsonErr != nil {
		if err != nil {
			return contracts.SetupResult{Err: err}
		}
		return contracts.SetupResult{Err: jsonErr}
	}
	if !status.LoggedIn {
		return contracts.SetupResult{State: contracts.SetupSignedOut}
	}
	plan := status.SubscriptionType
	if plan == "" {
		plan = status.AuthMethod
	}
	return contracts.SetupResult{State: contracts.SetupSignedIn, Name: plan}
}

func checkSetupKey(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	key := probe.Values[setupFieldKey]
	if strings.TrimSpace(key) == "" {
		return contracts.SetupResult{State: contracts.SetupKeyEmpty}
	}
	header := http.Header{"X-Api-Key": {key}, apiVersionHeader: {anthropicVersion}}
	status, err := probe.GetJSON(ctx, anthropicBaseURL+"/v1/models", header, nil)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: err}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return contracts.SetupResult{State: contracts.SetupKeyRefused}
	case status != http.StatusOK:
		return contracts.SetupResult{Err: contracts.ErrSetupStatus}
	}
	return contracts.SetupResult{State: contracts.SetupKeyAccepted}
}
