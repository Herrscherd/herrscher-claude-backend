package claude

import (
	"encoding/json"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	maxOpenToolCalls  = 256
	maxSeenToolCalls  = 4096
	maxToolErrorRunes = 200
	maxCallIDBytes    = 256
	maxToolNameBytes  = 256
)

const (
	boundMessage         = "tool calls reach a bound of the turn, later starts carry no lifecycle"
	flagMessage          = "tool_result is_error is not a boolean, its call keeps only its start"
	unclaimedTaskMessage = "a Task has an ID the turn cannot record or already holds, it starts no subagent"
)

type onceWarning struct {
	reported bool
}

func (w *onceWarning) claim() bool {
	if w.reported {
		return false
	}
	w.reported = true
	return true
}

func warnBoundOnce(gate *onceWarning, name string, limit int) {
	if gate.claim() {
		slog.Warn(boundMessage, "bound", name, "limit", limit)
	}
}

func (p *turnParser) toolStart(block contentBlock) contracts.BackendEvent {
	detail := toolDetail(block.Input)
	event := contracts.BackendEvent{Kind: contracts.BackendKindTool, Tool: block.Name, Detail: detail}
	reserved := p.reserveCallID(block.ID)
	if !reserved || !openableToolName(block.Name) {
		return event
	}
	if len(p.openCalls) >= maxOpenToolCalls {
		warnBoundOnce(&p.openBound, "max_open", maxOpenToolCalls)
		return event
	}
	event.ToolCall = &contracts.ToolCall{ID: block.ID, Tool: block.Name, Detail: detail, State: contracts.ToolCallStarted}
	p.openCalls[block.ID] = block.Name
	return event
}

func openableToolName(name string) bool {
	return name != "" && len(name) <= maxToolNameBytes
}

func (p *turnParser) callIDSeen(callID string) bool {
	_, seen := p.seenCalls[callID]
	return seen
}

func (p *turnParser) reserveCallID(callID string) bool {
	if callID == "" || len(callID) > maxCallIDBytes {
		return false
	}
	if p.callIDSeen(callID) {
		return false
	}
	if len(p.seenCalls) >= maxSeenToolCalls {
		warnBoundOnce(&p.seenBound, "max_seen", maxSeenToolCalls)
		return false
	}
	p.seenCalls[callID] = struct{}{}
	return true
}

func (p *turnParser) toolFinish(block toolResultBlock) (contracts.BackendEvent, bool) {
	tool, open := p.openCalls[block.ToolUseID]
	if !open {
		return contracts.BackendEvent{}, false
	}
	delete(p.openCalls, block.ToolUseID)
	if block.IsError.malformed {
		if p.flagWarning.claim() {
			slog.Warn(flagMessage)
		}
		return contracts.BackendEvent{}, false
	}
	texts, readable := readToolResult(block.Content)
	call := &contracts.ToolCall{ID: block.ToolUseID, Tool: tool, State: contracts.ToolCallSucceeded, OutputBytes: toolResultSize(texts, readable)}
	if block.IsError.failed {
		call.State = contracts.ToolCallFailed
		call.Error = truncateRunes(strings.TrimSpace(strings.Join(texts, "\n")), maxToolErrorRunes)
	}
	return contracts.BackendEvent{Kind: contracts.BackendKindToolDone, ToolCall: call}, true
}

func (p *turnParser) warnUnclaimedTask() {
	if p.unclaimedTaskWarning.claim() {
		slog.Warn(unclaimedTaskMessage)
	}
}

func toolResultSize(texts []string, readable bool) *int {
	if !readable {
		return nil
	}
	size := 0
	for _, text := range texts {
		size += len(text)
	}
	return &size
}

type toolResultPart struct {
	Type string  `json:"type"`
	Text *string `json:"text"`
}

func readToolResult(content json.RawMessage) ([]string, bool) {
	if string(content) == "null" {
		return nil, false
	}
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []string{text}, true
	}
	var parts []json.RawMessage
	if json.Unmarshal(content, &parts) != nil {
		return nil, false
	}
	var texts []string
	readable := true
	for _, raw := range parts {
		part, ok := decodeToolResultPart(raw)
		if !ok {
			readable = false
			continue
		}
		if part.Type == blockText && *part.Text != "" {
			texts = append(texts, *part.Text)
		}
	}
	return texts, readable
}

func decodeToolResultPart(raw json.RawMessage) (toolResultPart, bool) {
	var part *toolResultPart
	if json.Unmarshal(raw, &part) != nil || part == nil {
		return toolResultPart{}, false
	}
	if part.Type == blockText && part.Text == nil {
		return toolResultPart{}, false
	}
	return *part, true
}
