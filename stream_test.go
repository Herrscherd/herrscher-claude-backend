package claude

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStreamBaseStripsLegacyFlags(t *testing.T) {
	got := streamBase([]string{"claude", "-p", "--continue"})
	if strings.Join(got, " ") != "claude" {
		t.Fatalf("base = %v, want [claude]", got)
	}
	if strings.Join(streamBase(nil), " ") != "claude" {
		t.Fatal("empty base should default to claude")
	}
	keep := streamBase([]string{"claude", "--permission-mode", "acceptEdits"})
	if strings.Join(keep, " ") != "claude --permission-mode acceptEdits" {
		t.Fatalf("base = %v, want extra args preserved", keep)
	}
	argv := streamArgv(streamBase([]string{"claude", "-p", "--continue"}), "", "")
	n := 0
	for _, f := range argv {
		if f == "-p" {
			n++
		}
		if f == "--continue" {
			t.Fatalf("--continue leaked into argv: %v", argv)
		}
	}
	if n != 1 {
		t.Fatalf("expected exactly one -p, got %d in %v", n, argv)
	}
}

func TestUserLineShape(t *testing.T) {
	line, err := userLine("hi there")
	if err != nil {
		t.Fatal(err)
	}
	if len(line) == 0 || line[len(line)-1] != '\n' {
		t.Fatalf("expected newline-terminated line, got %q", line)
	}
	var v struct {
		Type    string `json:"type"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &v); err != nil {
		t.Fatalf("not valid json: %v", err)
	}
	if v.Type != "user" || v.Message.Role != "user" || v.Message.Content != "hi there" {
		t.Fatalf("wrong shape: %+v", v)
	}
}
