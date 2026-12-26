package claude

import contracts "github.com/Herrscherd/herrscher-contracts"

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
	tokenIssuer            = "Console"
)

func backendDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{
			Command: []string{backendKind, "auth", "login"},
			Form:    contracts.LoginBrowser,
			Issuer:  loginIssuer,
		},
		Status:  []string{backendKind, "auth", "status"},
		Install: []string{"npm", "install", "-g", "@anthropic-ai/claude-code"},
		Home: contracts.HomeDeclaration{
			Env: envClaudeConfigDir,
			Dir: nativeConfigDirName,
		},
		Gateway: contracts.GatewayEnv{
			BaseURLEnv: envAnthropicBaseURL,
			TokenEnv:   envAnthropicKey,
			ModelEnv:   envAnthropicModel,
			Provider:   anthropicProvider,
		},
		Quota: contracts.QuotaDeclaration{
			Markers: []string{usageLimitReached},
		},
		Token: contracts.TokenDeclaration{
			Env:          envClaudeCodeOAuth,
			VaultPrefix:  claudeOAuthVaultPrefix,
			SetupCommand: []string{backendKind, "setup-token"},
			Issuer:       tokenIssuer,
		},
		Usage: contracts.UsageDeclaration{
			Name:  usageName,
			Glyph: usageGlyph,
			Tone:  usageTone,

			Unpriced: unpricedModels(),
		},
		Upstream: contracts.UpstreamDeclaration{
			BaseURL: anthropicBaseURL,
			Auth:    contracts.GatewayAuthXAPIKey,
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
	}
}

func unpricedModels() []string {
	return []string{claudeSyntheticName, "synthetic"}
}

func ownedPaths() contracts.OwnedPaths {
	instructions := []string{claudeDirName + "/" + instructionsFileName, claudeDirName + "/" + userNotesFileName}
	return contracts.OwnedPaths{
		Worktree: append([]string{mcpConfigFileName, settingsRelative, localSettingsRelative}, instructions...),
		Merged: []contracts.MergedFile{
			{Path: settingsRelative, Lists: []string{"permissions.allow", hooksKey}},
			{Path: localSettingsRelative, Lists: []string{managedServersKey, hooksKey}},
		},
		Overwritten: instructions,
		IgnoredDirs: []string{claudeDirName},
	}
}
