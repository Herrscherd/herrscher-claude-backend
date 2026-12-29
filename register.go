package claude

import (
	"context"

	"github.com/Herrscherd/herrscher-backend-kit/assets"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const backendKind = "claude"

func init() {
	texts := newMessages()
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:        backendKind,
			DisplayName: "Claude Code",
			Logo:        "claude",
			Category:    contracts.CategoryBackend,
			Status:      contracts.StatusLive,
			Maker:       "Anthropic",
			Access:      contracts.AccessBoth,
			Config: []contracts.Setting{
				{Key: "cmd", Env: envClaudeCmd, Help: texts.english(keySettingCmd), Default: backendKind},
				{Key: "model", Env: "CLAUDE_MODEL", Help: texts.english(keySettingModel)},
				{Key: "effort", Env: "CLAUDE_EFFORT", Help: texts.english(keySettingEffort)},
				{Key: "stream", Env: "CLAUDE_STREAM", Help: texts.english(keySettingStream), Default: "true"},
				{Key: "dir", Env: "CLAUDE_DIR", Help: texts.english(keySettingDir)},
				{Key: "kind", Env: "CLAUDE_KIND", Help: texts.english(keySettingKind)},
				{Key: "env", Env: "", Help: texts.english(keySettingEnv)},
				{Key: "skill-root", Env: "", Help: texts.english(keySettingSkillRoot)},
				{Key: "library-root", Env: "", Help: texts.english(keySettingLibraryRoot)},
			},
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool, Compactor: true, HistoryEditor: true},
		},
		Declaration: backendDeclaration(),
		Setup:       setupDeclaration(),
		Catalog:     assets.Folder{Files: setupFiles, Name: "setup"},
		UI:          assets.Folder{Files: uiFiles, Name: "ui"},
		Discover:    discover,
		Probe:       probe,
		Limits:      limits,
		Backend: func(ctx context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
			return NewBackend(ctx, Config{
				Kind:        cfg.Get("kind"),
				Stream:      cfg.Get("stream") != "false",
				Cmd:         cfg.Get("cmd"),
				Effort:      cfg.Get("effort"),
				Model:       cfg.Get("model"),
				Dir:         cfg.Get("dir"),
				ResumeID:    cfg.Get("resume"),
				Env:         backend.ParseEnvSetting(cfg.Get("env")),
				SkillRoot:   cfg.Get("skill-root"),
				LibraryRoot: cfg.Get("library-root"),
			})
		},
	})
}
