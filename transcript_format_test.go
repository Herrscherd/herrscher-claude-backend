package claude

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const assistantLine = `{"type":"assistant","timestamp":"2026-12-09T10:00:00Z","sessionId":"s1","requestId":"r1","message":{"id":"m1","model":"claude-alpha","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":2,"cache_creation_input_tokens":3,"speed":"fast","cache_creation":{"ephemeral_1h_input_tokens":1}}}}`

func readEvents(reader contracts.TranscriptReader, lines ...string) []contracts.TokenEvent {
	var events []contracts.TokenEvent
	for _, line := range lines {
		reader.Line([]byte(line), func(event contracts.TokenEvent) { events = append(events, event) })
	}
	return events
}

func TestTranscriptLineEmitsItsTokensWithSessionModelAndFastFlag(t *testing.T) {
	events := readEvents(transcriptFormat{}.NewReader(""), assistantLine)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	got := events[0]
	if got.Session != "s1" || got.Model != "claude-alpha" || !got.Fast {
		t.Fatalf("event = %+v, want session s1, model claude-alpha, fast", got)
	}
	if got.In != 10 || got.Out != 5 || got.CacheRead != 2 || got.CacheCreate != 3 || got.CacheWriteLong != 1 {
		t.Fatalf("tokens = %+v, want in 10 out 5 cache read 2 create 3 hour 1", got)
	}
}

func TestTranscriptLineCountsARepeatedMessageOnce(t *testing.T) {
	events := readEvents(transcriptFormat{}.NewReader(""), assistantLine, assistantLine)
	if len(events) != 1 {
		t.Fatalf("events = %d for a repeated message and request, want 1", len(events))
	}
}

func TestTranscriptLineIgnoresSyntheticModelsAndNonAssistantLines(t *testing.T) {
	synthetic := `{"type":"assistant","timestamp":"2026-12-09T10:00:00Z","message":{"id":"m2","model":"<synthetic>","usage":{"input_tokens":1}}}`
	user := `{"type":"user","timestamp":"2026-12-09T10:00:00Z","message":{"id":"m3","model":"claude-alpha","usage":{"input_tokens":1}}}`
	if events := readEvents(transcriptFormat{}.NewReader(""), synthetic, user); len(events) != 0 {
		t.Fatalf("events = %+v, want none", events)
	}
}

func TestTranscriptLineEmitsAnAdvisorIterationOnItsOwnModel(t *testing.T) {
	advisor := `{"type":"assistant","timestamp":"2026-12-09T10:00:00Z","sessionId":"s1","requestId":"r9","message":{"id":"m9","model":"claude-alpha","usage":{"input_tokens":4,"iterations":[{"type":"advisor_message","model":"claude-beta","input_tokens":7,"output_tokens":2}]}}}`
	events := readEvents(transcriptFormat{}.NewReader(""), advisor, advisor)
	if len(events) != 2 {
		t.Fatalf("events = %d, want the main call and one advisor call, once each", len(events))
	}
	if events[1].Model != "claude-beta" || events[1].In != 7 {
		t.Fatalf("advisor event = %+v, want model claude-beta with 7 input tokens", events[1])
	}
}

func TestTranscriptDirUnderTheProfileRefusesAnEmptyProfile(t *testing.T) {
	if _, ok := (transcriptFormat{}).Dir(""); ok {
		t.Fatal("an empty profile directory yielded a transcript directory")
	}
	profile := filepath.Join(string(filepath.Separator), "accounts", "work")
	dir, ok := (transcriptFormat{}).Dir(profile)
	if !ok || dir != filepath.Join(profile, "projects") {
		t.Fatalf("Dir = %q, %v, want the projects folder of the profile", dir, ok)
	}
}
