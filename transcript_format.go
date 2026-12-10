package claude

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	claudeAssistantMark = `"type":"assistant"`
	claudeUsageMark     = `"usage"`
	claudeFastSpeed     = "fast"
	claudeAdvisorType   = "advisor_message"
	claudeAdvisorSuffix = ":advisor:"
	claudeSyntheticName = "<synthetic>"
	claudeProjectsDir   = "projects"
)

type transcriptFormat struct{}

func (transcriptFormat) Dir(profileDir string) (string, bool) {
	if profileDir == "" {
		return "", false
	}
	return filepath.Join(profileDir, claudeProjectsDir), true
}

func (transcriptFormat) NewReader(string) contracts.TranscriptReader {
	return transcriptReader{}
}

type transcriptReader struct{}

type claudeLine struct {
	Type      string        `json:"type"`
	Timestamp time.Time     `json:"timestamp"`
	SessionID string        `json:"sessionId"`
	RequestID string        `json:"requestId"`
	Message   claudeMessage `json:"message"`
}

type claudeMessage struct {
	ID    string       `json:"id"`
	Model string       `json:"model"`
	Usage *claudeUsage `json:"usage"`
}

type claudeUsage struct {
	claudeTokens

	Speed         string            `json:"speed"`
	CacheCreation claudeCacheTiers  `json:"cache_creation"`
	Iterations    []claudeIteration `json:"iterations"`
}

type claudeTokens struct {
	Input       int64 `json:"input_tokens"`
	CacheRead   int64 `json:"cache_read_input_tokens"`
	CacheCreate int64 `json:"cache_creation_input_tokens"`
	Output      int64 `json:"output_tokens"`
}

type claudeCacheTiers struct {
	Hour int64 `json:"ephemeral_1h_input_tokens"`
}

type claudeIteration struct {
	claudeTokens

	Type          string           `json:"type"`
	Model         string           `json:"model"`
	CacheCreation claudeCacheTiers `json:"cache_creation"`
}

func (r transcriptReader) Line(line []byte, emit func(contracts.TokenEvent)) {
	if !bytes.Contains(line, []byte(claudeAssistantMark)) || !bytes.Contains(line, []byte(claudeUsageMark)) {
		return
	}
	var parsed claudeLine
	if json.Unmarshal(line, &parsed) != nil || parsed.Type != "assistant" || parsed.Message.Usage == nil {
		return
	}
	model := parsed.Message.Model
	if !priceableModel(model) || parsed.Timestamp.IsZero() {
		return
	}
	usage := parsed.Message.Usage
	dedupe := parsed.Message.ID + ":" + parsed.RequestID
	keyed := parsed.Message.ID != "" || parsed.RequestID != ""
	event := claudeEvent(parsed, model, usage.Speed == claudeFastSpeed, usage.claudeTokens, usage.CacheCreation)
	event.DedupeKey = dedupeKey(keyed, dedupe)
	emit(event)
	r.advisors(parsed, usage, dedupe, keyed, emit)
}

func (r transcriptReader) advisors(parsed claudeLine, usage *claudeUsage, dedupe string, keyed bool, emit func(contracts.TokenEvent)) {
	fast := usage.Speed == claudeFastSpeed
	for index, iteration := range usage.Iterations {
		if iteration.Type != claudeAdvisorType || !priceableModel(iteration.Model) {
			continue
		}
		event := claudeEvent(parsed, iteration.Model, fast, iteration.claudeTokens, iteration.CacheCreation)
		event.DedupeKey = dedupeKey(keyed, dedupe+claudeAdvisorSuffix+strconv.Itoa(index))
		emit(event)
	}
}

func claudeEvent(line claudeLine, model string, fast bool, tokens claudeTokens, tiers claudeCacheTiers) contracts.TokenEvent {
	return contracts.TokenEvent{
		At:             line.Timestamp,
		Session:        line.SessionID,
		Model:          model,
		Fast:           fast,
		In:             tokens.Input,
		Out:            tokens.Output,
		CacheRead:      tokens.CacheRead,
		CacheCreate:    tokens.CacheCreate,
		CacheWriteLong: tiers.Hour,
	}
}

func dedupeKey(keyed bool, key string) string {
	if !keyed {
		return ""
	}
	return key
}

func priceableModel(model string) bool {
	return model != "" && model != claudeSyntheticName
}
