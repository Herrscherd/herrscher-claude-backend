package claude

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

func TestRunCmdPreservesChildEnvironment(t *testing.T) {
	t.Setenv("CLAUDE_BACKEND_SENTINEL", "preserved")
	got, err := runCmd(context.Background(), "sh", nil, contracts.Prompt{Content: `printf '%s' "$CLAUDE_BACKEND_SENTINEL"`})
	if err != nil {
		t.Fatal(err)
	}
	if got != "preserved" {
		t.Fatalf("CLAUDE_BACKEND_SENTINEL = %q, want preserved", got)
	}
}

func TestRunCmdIncludesAttachmentsInPrompt(t *testing.T) {
	got, err := runCmd(context.Background(), "cat", nil, contracts.Prompt{
		Content:     "look",
		Attachments: []string{"/tmp/a.png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "look\n\n[Attached image: /tmp/a.png]"
	if got != want {
		t.Fatalf("prompt = %q, want %q", got, want)
	}
}

func TestOneShotDeliversTurnContentOnceOnStdin(t *testing.T) {
	script := filepath.Join(t.TempDir(), "report-argv.sh")
	body := "#!/bin/sh\nprintf 'argc=%s\\n' \"$#\"\ncat\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := runCmd(context.Background(), script, nil, contracts.Prompt{Content: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "argc=0\nhello"; got != want {
		t.Fatalf("oneshot child saw %q, want %q: the turn must reach the child once, on stdin", got, want)
	}
}

func TestOneShotDeliversPromptAboveArgumentLimit(t *testing.T) {
	content := strings.Repeat("x", 200*1024)
	got, err := runCmd(context.Background(), "cat", nil, contracts.Prompt{Content: content})
	if err != nil {
		t.Fatalf("oneshot turn of 200 KiB: %v", err)
	}
	if got != content {
		t.Fatalf("oneshot child echoed %d bytes, want the %d-byte turn", len(got), len(content))
	}
}

func TestClaudeBackendsAreSkillNative(t *testing.T) {
	for _, kind := range []string{"stream", "oneshot"} {
		engine, err := NewBackend(context.Background(), Config{Kind: kind, Cmd: "claude"})
		if err != nil {
			t.Fatalf("NewBackend(%s): %v", kind, err)
		}
		skilled, ok := engine.(backend.SkillNative)
		if !ok || !skilled.NativeSkills() {
			t.Fatalf("%s backend does not report native skills", kind)
		}
	}
}

func TestNewBackendSelection(t *testing.T) {
	if _, ok := mustBackend(t, Config{Kind: "oneshot", Cmd: "foo"}).(*oneShotResponder); !ok {
		t.Fatal("oneshot backend should yield oneShotResponder")
	}
	if _, ok := mustBackend(t, Config{Kind: "stream", Cmd: "claude"}).(*streamResponder); !ok {
		t.Fatal("stream backend should yield streamResponder")
	}
}

func TestNewBackendOneshotRequiresCmd(t *testing.T) {
	if _, err := NewBackend(context.Background(), Config{Kind: "oneshot"}); err == nil {
		t.Fatal("oneshot backend with empty Cmd should error")
	}
}

func mustBackend(t *testing.T, c Config) backend.Backend {
	t.Helper()
	b, err := NewBackend(context.Background(), c)
	if err != nil {
		t.Fatalf("NewBackend(%+v): %v", c, err)
	}
	return b
}
