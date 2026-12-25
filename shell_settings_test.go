package claude

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestShellSettingsFilesCoverTheProjectAndTheHome(t *testing.T) {
	got := shellSettings{}.Files("/work/agent", "/home/op")
	want := []string{
		filepath.FromSlash("/work/agent/.claude/settings.json"),
		filepath.FromSlash("/work/agent/.claude/settings.local.json"),
		filepath.FromSlash("/home/op/.claude/settings.json"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Files = %q, want %q", got, want)
	}
	if got := (shellSettings{}).Files("", "/home/op"); !slices.Equal(got, want[2:]) {
		t.Fatalf("Files without a project = %q, want %q", got, want[2:])
	}
}

func TestShellSettingsHooksAreTheCommandsRunBeforeATool(t *testing.T) {
	cases := map[string][]string{
		`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"one"}]},{"hooks":[{"command":"two"}]}]}}`: {"one", "two"},
		`{"hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[{"command":"one"}]}]}}`:                              nil,
		`{not json`: nil,
	}
	for settings, want := range cases {
		if got := (shellSettings{}).Hooks([]byte(settings)); !slices.Equal(got, want) {
			t.Errorf("Hooks(%s) = %q, want %q", settings, got, want)
		}
	}
}

func TestShellSettingsGovernByAskAndDenyRules(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		command string
		want    bool
	}{
		{"ask exact", `{"permissions":{"ask":["Bash(ls)"]}}`, "ls", true},
		{"ask exact does not match longer", `{"permissions":{"ask":["Bash(ls)"]}}`, "ls -la", false},
		{"deny prefix", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git log -3", true},
		{"deny prefix matches the bare command", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git log", true},
		{"deny prefix is word bounded", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git logger", false},
		{"deny wildcard", `{"permissions":{"deny":["Bash(rg *)"]}}`, "rg foo", true},
		{"deny wildcard needs its word", `{"permissions":{"deny":["Bash(rg *)"]}}`, "rgx", false},
		{"ask on all Bash", `{"permissions":{"ask":["Bash"]}}`, "anything", true},
		{"allow does not govern", `{"permissions":{"allow":["Bash(git status)"]}}`, "git status", false},
		{"other tools do not govern", `{"permissions":{"ask":["Read(ls)"]}}`, "ls", false},
		{"unparseable settings govern", `{not json`, "ls", true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := (shellSettings{}).Governs([]byte(tt.body), tt.command); got != tt.want {
				t.Fatalf("Governs(%q) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}
