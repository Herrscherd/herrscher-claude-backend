package claude

import (
	"bufio"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestStreamArgv(t *testing.T) {
	got := streamArgv([]string{"claude", "--permission-mode", "acceptEdits"}, "claude-haiku", "sess-9")
	want := []string{
		"claude", "--permission-mode", "acceptEdits",
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--model", "claude-haiku",
		"--resume", "sess-9",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("argv =\n  %v\nwant\n  %v", got, want)
	}

	bare := streamArgv([]string{"claude"}, "", "")
	for _, f := range bare {
		if f == "--model" || f == "--resume" {
			t.Fatalf("did not expect %q in %v", f, bare)
		}
	}
}

func TestStreamSessionSend(t *testing.T) {
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	go func() {
		br := bufio.NewReader(stdinR)
		if _, err := br.ReadBytes('\n'); err != nil {
			return
		}
		mustWriteString(t, stdoutW,
			`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`+"\n"+
				`{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}]}}`+"\n"+
				`{"type":"result","subtype":"success","is_error":false,"result":"hello back","total_cost_usd":0.002,"session_id":"abc"}`+"\n")
		mustClose(t, stdoutW)
	}()

	s := newStreamSession(stdinW, stdoutR)
	var got []contracts.BackendEvent
	tr, err := s.Send(context.Background(), "hello", func(e contracts.BackendEvent) { got = append(got, e) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Text != "hello back" {
		t.Fatalf("text = %q, want 'hello back'", tr.Text)
	}
	if s.sessID != "abc" {
		t.Fatalf("session id not recorded: %q", s.sessID)
	}
	if len(got) < 1 || got[0].Kind != "tool" || got[0].Tool != "Bash" {
		t.Fatalf("expected a Bash tool event, got %+v", got)
	}
}

func TestNewBackendAddsTheSkillRootAsOneArgument(t *testing.T) {
	root := "/work/my repo/.herrscher"
	backend, err := NewBackend(t.Context(), Config{Kind: "stream", Cmd: "claude --permission-mode acceptEdits", SkillRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	responder, ok := backend.(*streamResponder)
	if !ok {
		t.Fatalf("backend %T, want a stream responder", backend)
	}
	want := []string{"claude", "--permission-mode", "acceptEdits", "--add-dir", root}
	if strings.Join(responder.base, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("base %q, want %q so the learned skills under the root load as native skills", responder.base, want)
	}
}

func TestNewBackendAddsTheLibraryRootAfterTheSkillRoot(t *testing.T) {
	library := "/state/skill-library/projected"
	backend, err := NewBackend(t.Context(), Config{Kind: "stream", Cmd: "claude", SkillRoot: "/work/.herrscher", LibraryRoot: library})
	if err != nil {
		t.Fatal(err)
	}
	responder, ok := backend.(*streamResponder)
	if !ok {
		t.Fatalf("backend %T, want a stream responder", backend)
	}
	want := []string{"claude", "--add-dir", "/work/.herrscher", "--add-dir", library}
	if strings.Join(responder.base, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("base %q, want %q so the library skills load beside the learned ones", responder.base, want)
	}
}

func TestNewBackendAddsTheLibraryRootWithoutASkillRoot(t *testing.T) {
	backend, err := NewBackend(t.Context(), Config{Kind: "stream", Cmd: "claude", LibraryRoot: "/state/skill-library/projected"})
	if err != nil {
		t.Fatal(err)
	}
	responder, ok := backend.(*streamResponder)
	if !ok {
		t.Fatalf("backend %T, want a stream responder", backend)
	}
	want := []string{"claude", "--add-dir", "/state/skill-library/projected"}
	if strings.Join(responder.base, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("base %q, want %q", responder.base, want)
	}
}

func TestNewBackendWithoutASkillRootAddsNoDirectory(t *testing.T) {
	backend, err := NewBackend(t.Context(), Config{Kind: "stream", Cmd: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	responder, ok := backend.(*streamResponder)
	if !ok {
		t.Fatalf("backend %T, want a stream responder", backend)
	}
	if slices.Contains(responder.base, "--add-dir") {
		t.Fatalf("base %q carries --add-dir with no skill root", responder.base)
	}
}
