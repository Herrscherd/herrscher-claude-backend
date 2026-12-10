package claude

import contracts "github.com/Herrscherd/herrscher-contracts"

const (
	envClaudeConfigDir  = "CLAUDE_CONFIG_DIR"
	envAnthropicKey     = "ANTHROPIC_API_KEY"
	envAnthropicBaseURL = "ANTHROPIC_BASE_URL"
	envMCPConfig        = "HERRSCHER_MCP_CONFIG"
)

func backendDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{
			Command: []string{backendKind, "auth", "login"},
			Form:    contracts.LoginBrowser,
		},
		Status: []string{backendKind, "auth", "status"},
		Home: contracts.HomeDeclaration{
			Env: envClaudeConfigDir,
			Dir: nativeConfigDirName,
		},
		Gateway: contracts.GatewayEnv{
			BaseURLEnv: envAnthropicBaseURL,
			TokenEnv:   envAnthropicKey,
		},
		Quota: contracts.QuotaDeclaration{
			Markers: []string{usageLimitReached},
		},
		Workspace:   workspacePreparer{},
		Transcripts: transcriptFormat{},
	}
}
