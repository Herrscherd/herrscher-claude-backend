package claude

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDeclarationValidates(t *testing.T) {
	if err := backendDeclaration().Validate(); err != nil {
		t.Fatalf("declaration refused: %v", err)
	}
}

func TestDeclarationPointsTheProfileAtTheConfigDir(t *testing.T) {
	env, err := backendDeclaration().ProfileEnv("/accounts/work")
	if err != nil {
		t.Fatalf("ProfileEnv: %v", err)
	}
	if got := env[envClaudeConfigDir]; got != "/accounts/work" {
		t.Fatalf("%s = %q, want the profile directory", envClaudeConfigDir, got)
	}
}

func TestDeclarationRoutesTheGatewayThroughTheAPIKey(t *testing.T) {
	gateway := backendDeclaration().Gateway
	if gateway.BaseURLEnv != envAnthropicBaseURL || gateway.TokenEnv != envAnthropicKey {
		t.Fatalf("gateway = %+v, want base URL %s and token %s", gateway, envAnthropicBaseURL, envAnthropicKey)
	}
}

func TestDeclarationStatusIsTheSignedInProbe(t *testing.T) {
	want := []string{"claude", "auth", "status"}
	if !slices.Equal(backendDeclaration().Status, want) {
		t.Fatalf("Status = %v, want %v", backendDeclaration().Status, want)
	}
}

func TestDeclarationLogsInThroughTheBrowser(t *testing.T) {
	login := backendDeclaration().Login
	if want := []string{"claude", "auth", "login"}; !slices.Equal(login.Command, want) {
		t.Fatalf("Login.Command = %v, want %v", login.Command, want)
	}
	if login.Form != contracts.LoginBrowser {
		t.Fatalf("Login.Form = %v, want the browser form", login.Form)
	}
}

func TestDeclarationKeepsTheDefaultHomeInTheClaudeDirectory(t *testing.T) {
	if got := backendDeclaration().Home.Dir; got != ".claude" {
		t.Fatalf("Home.Dir = %q, want .claude", got)
	}
}

func TestDeclarationRecognisesTheUsageLimitPhrase(t *testing.T) {
	want := []string{"usage_limit_reached"}
	if got := backendDeclaration().Quota.Markers; !slices.Equal(got, want) {
		t.Fatalf("Quota.Markers = %v, want %v", got, want)
	}
}
