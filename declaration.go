package claude

import (
	"github.com/Herrscherd/herrscher-contracts/backend"
)

const (
	envClaudeConfigDir     = "CLAUDE_CONFIG_DIR"
	envAnthropicKey        = "ANTHROPIC_API_KEY"
	envAnthropicBaseURL    = "ANTHROPIC_BASE_URL"
	envAnthropicModel      = "ANTHROPIC_MODEL"
	envMCPConfig           = "HERRSCHER_MCP_CONFIG"
	envClaudeCodeOAuth     = "CLAUDE_CODE_OAUTH_TOKEN"
	claudeOAuthVaultPrefix = "claude-oauth."
	anthropicProvider      = "anthropic"
	usageName              = "Claude"
	usageGlyph             = "✳"
	usageTone              = 0xe08a6a
	anthropicBaseURL       = "https://api.anthropic.com"
	skillsDir              = nativeConfigDirName + "/skills"
	loginIssuer            = "claude.ai"
)

func backendDeclaration() *backend.Declaration {
	return &backend.Declaration{
		Login: backend.LoginDeclaration{
			Command: []string{backendKind, "auth", "login"},
			Form:    backend.LoginBrowser,
			Issuer:  loginIssuer,
		},
		Status:  []string{backendKind, "auth", "status"},
		Install: []string{"npm", "install", "-g", "@anthropic-ai/claude-code"},
		Home: backend.HomeDeclaration{
			Env: envClaudeConfigDir,
			Dir: nativeConfigDirName,
		},
		Gateway: backend.GatewayEnv{
			BaseURLEnv: envAnthropicBaseURL,
			TokenEnv:   envAnthropicKey,
			ModelEnv:   envAnthropicModel,
			Provider:   anthropicProvider,
		},
		Quota: backend.QuotaDeclaration{
			Markers: []string{usageLimitReached},
		},
		Token: backend.TokenDeclaration{
			Env:          envClaudeCodeOAuth,
			VaultPrefix:  claudeOAuthVaultPrefix,
			SetupCommand: []string{backendKind, "setup-token"},
			Issuer:       loginIssuer,
		},
		Usage: backend.UsageDeclaration{
			Name:  usageName,
			Glyph: usageGlyph,
			Tone:  usageTone,

			Unpriced: unpricedModels(),
		},
		Upstream: backend.UpstreamDeclaration{
			BaseURL: anthropicBaseURL,
			Auth:    backend.GatewayAuthXAPIKey,
		},
		SkillsDir:     skillsDir,
		Conversations: conversationFormat{},
		ShellSettings: shellSettings{},
		Resumable:     true,
		LoginStatus:   loginStatus{},
		Workspace:     workspacePreparer{},
		Transcripts:   transcriptFormat{},
		SessionMCPEnv: envMCPConfig,
		Owned:         ownedPaths(),
		Keybindings:   keybindings(),
		MCPFiles: backend.MCPFilesDeclaration{
			User:        userMCPConfigFile,
			Worktree:    mcpConfigFileName,
			Section:     mcpServersKey,
			AlwaysLoads: true,
		},
	}
}

func unpricedModels() []string {
	return []string{claudeSyntheticName, "synthetic"}
}

func ownedPaths() backend.OwnedPaths {
	instructions := []string{claudeDirName + "/" + instructionsFileName, claudeDirName + "/" + userNotesFileName}
	return backend.OwnedPaths{
		Worktree: append([]string{mcpConfigFileName, settingsRelative, localSettingsRelative}, instructions...),
		Merged: []backend.MergedFile{
			{Path: settingsRelative, Lists: []string{"permissions.allow", hooksKey}},
			{Path: localSettingsRelative, Lists: []string{managedServersKey, hooksKey}},
		},
		Overwritten: instructions,
		IgnoredDirs: []string{claudeDirName},
	}
}
