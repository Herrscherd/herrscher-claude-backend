//go:build unix

package claude

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	descendantDeadline     = 10 * time.Second
	cancelTeardownDeadline = 500 * time.Millisecond
	descendantArgs         = "sleep 300"
)

type cmdResult struct {
	out string
	err error
}

type probeResult struct {
	report contracts.ProbeReport
	ok     bool
}

func fakeClaudeScript(t *testing.T, body string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+body+"\n"), 0o600); err != nil {
		t.Fatalf("write fake claude: %v", err)
	}
	return script
}

func spawnAndExit(pidFile string) string {
	return "sleep 300 &\necho $! > " + pidFile
}

func spawnAndWait(pidFile string) string {
	return spawnAndExit(pidFile) + "\nwait"
}

func escapedSpawnAndWait(pidFile string) string {
	return "setsid sh -c 'echo $$ > " + pidFile + "; exec sleep 300' &\nwait"
}

func readPID(pidFile string) (int, error) {
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

func awaitDescendantPID(t *testing.T, pidFile string) int {
	t.Helper()
	deadline := time.Now().Add(descendantDeadline)
	for {
		pid, readErr := readPID(pidFile)
		if readErr == nil {
			t.Cleanup(func() { killOwnedDescendant(t, pid) })
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid file %s never readable within 10 seconds: %v", pidFile, readErr)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func requireDescendantRunning(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(descendantDeadline)
	for !descendantRunning(t, pid) {
		if time.Now().After(deadline) {
			t.Fatalf("descendant %d never ran as %q within 10 seconds", pid, descendantArgs)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func descendantRunning(t *testing.T, pid int) bool {
	t.Helper()
	out, err := exec.CommandContext(context.WithoutCancel(t.Context()), "ps", "-o", "stat=,args=", "-p", strconv.Itoa(pid)).Output()
	if _, exited := errors.AsType[*exec.ExitError](err); exited {
		return false
	}
	if err != nil {
		t.Fatalf("ps for descendant %d: %v", pid, err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return false
	}
	isZombie := strings.HasPrefix(fields[0], "Z")
	return !isZombie && strings.Join(fields[1:], " ") == descendantArgs
}

func killOwnedDescendant(t *testing.T, pid int) {
	t.Helper()
	if !descendantRunning(t, pid) {
		return
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		t.Errorf("kill descendant %d: %v", pid, err)
	}
}

func awaitDescendantGone(t *testing.T, pid int, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for descendantRunning(t, pid) {
		if time.Now().After(deadline) {
			t.Fatalf("descendant %d survived the teardown", pid)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func requireSetsid(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid not available")
	}
}

func runCmdAsync(ctx context.Context, script string) <-chan cmdResult {
	done := make(chan cmdResult, 1)
	go func() {
		out, err := runCmd(ctx, "sh "+script, nil, contracts.Prompt{})
		done <- cmdResult{out: out, err: err}
	}()
	return done
}

func runProbeAsync(ctx context.Context, script string) <-chan probeResult {
	done := make(chan probeResult, 1)
	go func() {
		var into map[string]any
		report, ok := runProbeCommand(ctx, nil, &into, "sh", script)
		done <- probeResult{report: report, ok: ok}
	}()
	return done
}

func TestStreamCloseKillsDescendants(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndWait(pidFile))
	sess, err := startStreamSession(t.Context(), []string{"sh", script}, "", "", t.TempDir(), nil)
	if err != nil {
		t.Fatalf("startStreamSession: %v", err)
	}
	t.Cleanup(func() {
		if err := closeWithin(t, sess); err != nil {
			t.Errorf("cleanup Close: %v", err)
		}
	})
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	if err := closeWithin(t, sess); err != nil {
		t.Fatalf("Close: %v", err)
	}
	awaitDescendantGone(t, descendant, descendantDeadline)
}

func TestStreamContextCancelKillsDescendants(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndWait(pidFile))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sess, err := startStreamSession(ctx, []string{"sh", script}, "", "", t.TempDir(), nil)
	if err != nil {
		t.Fatalf("startStreamSession: %v", err)
	}
	t.Cleanup(func() {
		if err := closeWithin(t, sess); err != nil {
			t.Errorf("cleanup Close: %v", err)
		}
	})
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	cancel()
	awaitDescendantGone(t, descendant, cancelTeardownDeadline)
}

func TestOneshotCancelKillsDescendants(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndWait(pidFile))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := runCmdAsync(ctx, script)
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	cancel()
	awaitDescendantGone(t, descendant, cancelTeardownDeadline)
	if res := awaitWithin(t, done, "runCmd"); res.err == nil {
		t.Fatal("cancelled runCmd reported success")
	}
}

func TestOneshotCancelReturnsWhenDescendantEscapesGroup(t *testing.T) {
	t.Parallel()
	requireSetsid(t)
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, escapedSpawnAndWait(pidFile))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := runCmdAsync(ctx, script)
	requireDescendantRunning(t, awaitDescendantPID(t, pidFile))
	cancel()
	if res := awaitWithin(t, done, "runCmd"); res.err == nil {
		t.Fatal("cancelled runCmd reported success")
	}
}

func TestOneshotNormalExitKillsDescendantAndKeepsOutput(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndExit(pidFile)+"\necho answer")
	done := runCmdAsync(t.Context(), script)
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	res := awaitWithin(t, done, "runCmd")
	if res.err != nil {
		t.Fatalf("runCmd after a normal exit: %v", res.err)
	}
	if res.out != "answer\n" {
		t.Fatalf("output = %q, want the answer", res.out)
	}
	awaitDescendantGone(t, descendant, descendantDeadline)
}

func TestProbeCancelKillsDescendants(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndWait(pidFile))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := runProbeAsync(ctx, script)
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	cancel()
	awaitDescendantGone(t, descendant, cancelTeardownDeadline)
	if res := awaitWithin(t, done, "runProbeCommand"); res.ok {
		t.Fatal("cancelled probe reported a readable report")
	}
}

func TestProbeNormalExitKillsDescendants(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	script := fakeClaudeScript(t, spawnAndExit(pidFile)+"\necho '{}'")
	done := runProbeAsync(t.Context(), script)
	descendant := awaitDescendantPID(t, pidFile)
	requireDescendantRunning(t, descendant)
	res := awaitWithin(t, done, "runProbeCommand")
	if !res.ok {
		t.Fatal("probe after a normal exit did not read its report")
	}
	awaitDescendantGone(t, descendant, descendantDeadline)
}

const leaderGroupEnv = "HERRSCHER_TEST_LEADER_CHILD_PID_FILE"

func TestLeaderLeavesItsGroupHelper(t *testing.T) {
	pidFile := os.Getenv(leaderGroupEnv)
	if pidFile == "" {
		t.Skip("re-executed by TestCloseKillsALeaderThatLeftItsGroup only")
	}
	sleeper := exec.CommandContext(t.Context(), "sleep", "300")
	sleeper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := sleeper.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	if err := syscall.Setpgid(0, sleeper.Process.Pid); err != nil {
		t.Fatalf("join the child's group: %v", err)
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(sleeper.Process.Pid)+"\n"), 0o600); err != nil {
		t.Fatalf("write child pid: %v", err)
	}
	awaitParentExit(os.Getppid(), 2*time.Minute)
}

func awaitParentExit(parent int, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for os.Getppid() == parent && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
}

func TestCloseKillsALeaderThatLeftItsGroup(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test binary: %v", err)
	}
	cmd := child.Command{Argv: []string{"sh", "-c", `exec "$0" "-test.run=^TestLeaderLeavesItsGroupHelper$"`, self}}.Cmd(t.Context())
	cmd.Env = append(os.Environ(), leaderGroupEnv+"="+pidFile)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start leader: %v", err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("kill leader: %v", err)
		}
	})
	sess := newStreamSession(stdin, stdout)
	sess.cmd = cmd
	requireDescendantRunning(t, awaitDescendantPID(t, pidFile))
	if err := closeWithin(t, sess); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if cmd.ProcessState == nil {
		t.Fatal("Close returned before the leader was reaped")
	}
}
