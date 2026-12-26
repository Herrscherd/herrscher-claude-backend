package claude

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestStreamArgvCarriesTheEffortSetting(t *testing.T) {
	argv := configuredStreamArgv(Config{Cmd: "claude", Effort: "high"})
	if !hasPair(argv, "--effort", "high") {
		t.Fatalf("argv = %v, want --effort high", argv)
	}
}

func TestSessionEffortWinsOverTheSetting(t *testing.T) {
	argv := configuredStreamArgv(Config{Cmd: "claude --effort low", Effort: "high"})
	if !hasPair(argv, "--effort", "low") || slices.Contains(argv, "high") {
		t.Fatalf("argv = %v, want the session's --effort low alone", argv)
	}
}

func TestSessionEffortInEqualsFormWinsOverTheSetting(t *testing.T) {
	argv := configuredStreamArgv(Config{Cmd: "claude --effort=low", Effort: "high"})
	if slices.Contains(argv, "--effort") || slices.Contains(argv, "high") {
		t.Fatalf("argv = %v, want no second effort flag", argv)
	}
}

func TestNoEffortSettingAddsNoFlag(t *testing.T) {
	argv := configuredStreamArgv(Config{Cmd: "claude"})
	if slices.Contains(argv, "--effort") {
		t.Fatalf("argv = %v, want no --effort", argv)
	}
}

func TestOneShotCommandCarriesTheEffortSetting(t *testing.T) {
	if got := oneShotCommand(Config{Cmd: "claude -p", Effort: "max"}); got != "claude -p --effort max" {
		t.Fatalf("oneShotCommand = %q, want the effort flag appended", got)
	}
}

func TestUnknownEffortIsRefusedAtConstruction(t *testing.T) {
	_, err := NewBackend(context.Background(), Config{Kind: "stream", Cmd: "claude", Effort: "turbo"})
	if !errors.Is(err, ErrUnknownEffort) {
		t.Fatalf("err = %v, want ErrUnknownEffort", err)
	}
}

func TestEveryCLIEffortIsAccepted(t *testing.T) {
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
		if err := checkEffort(effort); err != nil {
			t.Fatalf("checkEffort(%q) = %v", effort, err)
		}
	}
}

func hasPair(argv []string, flag, value string) bool {
	for i := range len(argv) - 1 {
		if argv[i] == flag && argv[i+1] == value {
			return true
		}
	}
	return false
}
