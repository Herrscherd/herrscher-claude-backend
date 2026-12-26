package claude

import "testing"

func TestDeclarationNamesTheLoginIssuer(t *testing.T) {
	if got := backendDeclaration().Login.Issuer; got != "claude.ai" {
		t.Fatalf("Login.Issuer = %q, want claude.ai", got)
	}
}

func TestDeclarationNamesClaudeAIAsTheIssuerOfTheSetupToken(t *testing.T) {
	if got := backendDeclaration().Token.Issuer; got != "claude.ai" {
		t.Fatalf("Token.Issuer = %q, want claude.ai", got)
	}
}
