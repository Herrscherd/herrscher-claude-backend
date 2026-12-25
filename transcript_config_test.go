package claude

import (
	"path/filepath"
	"testing"
)

func TestOAuthChildReadsTheHomeConfigNotTheInheritedOne(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(configDirVar, "/leaked/config")

	dir, err := configDir(map[string]string{oauthEnvName: "oauth-token"})
	if err != nil {
		t.Fatalf("configDir: %v", err)
	}
	if want := filepath.Join(home, ".claude"); dir != want {
		t.Fatalf("configDir = %q, want %q: the OAuth child has no CLAUDE_CONFIG_DIR", dir, want)
	}
}

func TestProfileChildReadsTheInheritedConfig(t *testing.T) {
	t.Setenv(configDirVar, "/inherited/config")

	dir, err := configDir(make(map[string]string))
	if err != nil {
		t.Fatalf("configDir: %v", err)
	}
	if dir != "/inherited/config" {
		t.Fatalf("configDir = %q, want the inherited directory", dir)
	}
}
