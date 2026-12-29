package claude

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const endlessListingDeadline = 30 * time.Second

const signedInStatus = `{"loggedIn":true}`

const cliListing = `{"type":"system","subtype":"init"}
{"type":"control_response","response":{"subtype":"success","request_id":"list-models","response":{"models":[` +
	`{"value":"default","resolvedModel":"claude-large-9","displayName":"Default (recommended)","supportedEffortLevels":["low","high"]},` +
	`{"value":"large","resolvedModel":"claude-large-9","displayName":"Large 9","supportedEffortLevels":["low","high"]},` +
	`{"value":"claude-large-8","resolvedModel":"claude-large-8","displayName":"Large 8","overflow":true},` +
	`{"value":"claude-small-9","displayName":"Small 9"}]}}}`

func cliEnv(binary string) func(string) string {
	return func(name string) string {
		if name == envClaudeCmd {
			return binary
		}
		return ""
	}
}

func TestDiscoverReadsTheListOfTheCLIWithoutAnAPIKey(t *testing.T) {
	binary := fakeClaude(t, signedInStatus, cliListing)

	models, err := discover(context.Background(), plugin.DiscoveryAccess{Getenv: cliEnv(binary)})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 {
		t.Fatalf("models = %+v, want three", models)
	}
	large, retired, small := models[0], models[1], models[2]
	if large.ID != "claude-large-9" || large.Arg != "claude-large-9" || large.Label != "Large 9" || !large.Default || large.Hidden || len(large.Efforts) != 2 {
		t.Fatalf("default model = %+v", large)
	}
	if retired.ID != "claude-large-8" || !retired.Hidden || retired.Default || len(retired.Efforts) != 0 {
		t.Fatalf("overflow model = %+v, want it hidden", retired)
	}
	if small.ID != "claude-small-9" || small.Route != contracts.RouteNative {
		t.Fatalf("model without a resolved name = %+v", small)
	}
}

func TestDiscoverKeepsADefaultModelNamedNowhereElse(t *testing.T) {
	models := specsFromCLI([]cliModel{{Value: defaultModelAlias, ResolvedModel: "claude-new-1", DisplayName: "Default (recommended)"}})
	if len(models) != 1 || models[0].Label != "claude-new-1" || !models[0].Default {
		t.Fatalf("models = %+v, want the default one under its own ID", models)
	}
}

func TestDiscoverRefusesACLIThatDoesNotAnswer(t *testing.T) {
	binary := fakeClaude(t, signedInStatus, `{"type":"control_response","response":{"subtype":"error","request_id":"list-models"}}`)
	if _, err := discover(context.Background(), plugin.DiscoveryAccess{Getenv: cliEnv(binary)}); !errors.Is(err, errCLIModelsUnanswered) {
		t.Fatalf("err = %v, want errCLIModelsUnanswered", err)
	}
}

func TestDiscoverSkipsTheLinesThatAreNotFrames(t *testing.T) {
	binary := fakeClaude(t, signedInStatus, "a new version is available\n\n[\"x\"]\n\"x\"\n42\n{\"type\":\"system\",\"response\":\"x\"}\n"+cliListing)
	models, err := discover(context.Background(), plugin.DiscoveryAccess{Getenv: cliEnv(binary)})
	if err != nil || len(models) != 3 {
		t.Fatalf("models = %+v, err = %v, want the three of the listing", models, err)
	}
}

func TestDiscoverRefusesAnEndlessCLIListing(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\nif [ \"$1\" = auth ]; then echo '" + signedInStatus + "'; exit 0; fi\ntrap '' PIPE\nwhile :; do cat /dev/zero; done\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), endlessListingDeadline)
	defer cancel()
	_, err := discover(ctx, plugin.DiscoveryAccess{Getenv: cliEnv(binary)})
	if ctx.Err() != nil {
		t.Fatal("the endless listing ran until the deadline")
	}
	if !errors.Is(err, errCLIListingTooLarge) {
		t.Fatalf("err = %v, want errCLIListingTooLarge", err)
	}
	if strings.Contains(err.Error(), "signal") {
		t.Fatalf("err = %v, want no word of the kill that follows the bound", err)
	}
}

func TestDiscoverReportsTheEndOfTheListingContext(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := readCLI(ctx, cliEnv(binary), ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func signedOutClaude(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\nif [ \"$1\" = auth ]; then echo '{\"loggedIn\":false}'; exit 1; fi\necho '" + cliListing + "'\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}

func TestDiscoverReportsASignedOutCLIInsteadOfItsBuiltInList(t *testing.T) {
	models, err := discover(t.Context(), plugin.DiscoveryAccess{Getenv: cliEnv(signedOutClaude(t))})
	if !errors.Is(err, plugin.ErrSignedOut) || len(models) != 0 {
		t.Fatalf("models = %+v, err = %v, want ErrSignedOut and no model", models, err)
	}
}

func TestDiscoverKeepsTheGatewayModelsOfASignedOutCLI(t *testing.T) {
	gateway, _ := countingModelsServer(t, `{"data":[{"type":"model","id":"claude-large-9"}]}`)
	creds, err := contracts.NewGatewayCreds(gateway.URL, "gw-token")
	if err != nil {
		t.Fatal(err)
	}
	access := plugin.DiscoveryAccess{Gateway: creds, Policy: contracts.PolicyAll, Getenv: cliEnv(signedOutClaude(t))}
	models, err := discoverFrom(t.Context(), access, gateway.Client(), "http://unused.invalid")
	if err != nil || len(models) != 1 || models[0].Route != contracts.RouteGateway {
		t.Fatalf("models = %+v, err = %v, want the one model of the gateway", models, err)
	}
}

func TestDiscoverRefusesALoginStatusItCannotRead(t *testing.T) {
	_, err := discover(t.Context(), plugin.DiscoveryAccess{Getenv: cliEnv(fakeClaude(t, "not json", cliListing))})
	if err == nil || errors.Is(err, plugin.ErrSignedOut) {
		t.Fatalf("err = %v, want an unreadable login reported as it is", err)
	}
}

func TestDiscoverNamesAMissingCLI(t *testing.T) {
	_, err := discover(context.Background(), plugin.DiscoveryAccess{Getenv: cliEnv("herrscher-no-such-claude")})
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("err = %v, want exec.ErrNotFound", err)
	}
	if _, isParse := errors.AsType[*json.SyntaxError](err); isParse {
		t.Fatalf("err = %v, want no parse error of an output that was never printed", err)
	}
	if _, err := discover(context.Background(), plugin.DiscoveryAccess{Getenv: cliEnv(filepath.Join(t.TempDir(), "claude"))}); err == nil {
		t.Fatal("a missing binary lists no error")
	}
}
