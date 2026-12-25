package claude

import (
	"path/filepath"
	"testing"
)

func TestConversationFileIsTheProjectTranscript(t *testing.T) {
	if got, want := (conversationFormat{}).File("/work/tree.1", "tok"), filepath.Join("-work-tree-1", "tok.jsonl"); got != want {
		t.Fatalf("File = %q, want %q", got, want)
	}
}

func TestConversationMessageIDIsTheUUIDOfALine(t *testing.T) {
	for line, want := range map[string]string{
		`{"uuid":"a","sessionId":"s"}`: "a",
		`{"type":"attachment"}`:        "",
		`{"uuid":"c","sess`:            "",
	} {
		if got := (conversationFormat{}).MessageID([]byte(line)); got != want {
			t.Errorf("MessageID(%s) = %q, want %q", line, got, want)
		}
	}
}

func TestConversationRenameChangesTheSessionOfALineThatNamesOne(t *testing.T) {
	for line, want := range map[string]string{
		`{"uuid":"a","sessionId":"old"}`: `{"sessionId":"new","uuid":"a"}`,
		`{"uuid":"a"}`:                   `{"uuid":"a"}`,
		`not json`:                       `not json`,
	} {
		got, err := (conversationFormat{}).Rename([]byte(line), "new")
		if err != nil || string(got) != want {
			t.Errorf("Rename(%s) = %s, %v; want %s", line, got, err, want)
		}
	}
}
