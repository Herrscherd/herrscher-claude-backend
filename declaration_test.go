package claude

import (
	"slices"
	"testing"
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
