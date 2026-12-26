package claude

import (
	"encoding/json"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxToolErrorRunes = 200

const (
	flagMessage          = "tool_result is_error is not a boolean, its call keeps only its start"
	unclaimedTaskMessage = "a Task has an ID the turn cannot record or already holds, it starts no subagent"
	skillRefusedMessage  = "a Skill call names no usable skill, its call keeps none"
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

func (p *turnParser) toolStart(block contentBlock) contracts.BackendEvent {
	read := readToolInput(block.Name, block.Input)
	event := contracts.BackendEvent{Kind: contracts.BackendKindTool, Tool: block.Name, Detail: read.detail}
	if p.calls.Begin(block.ID, block.Name) {
		event.ToolCall = p.startedCall(block.ID, block.Name, read)
	}
	return event
}

func (p *turnParser) startedCall(id, tool string, read toolInput) *contracts.ToolCall {
	call := contracts.ToolCall{ID: id, Tool: tool, Detail: read.detail, Command: read.command, State: contracts.ToolCallStarted}
	if read.skillMalformed {
		p.warnSkillRefused()
	}
	if read.skill == "" {
		return &call
	}
	withSkill := call
	withSkill.Skill = read.skill
	if withSkill.Validate() == nil {
		return &withSkill
	}
	if call.Validate() == nil {
		p.warnSkillRefused()
	}
	return &call
}

func (p *turnParser) warnSkillRefused() {
	if p.skillWarning.claim() {
		slog.Warn(skillRefusedMessage)
	}
}

func (p *turnParser) toolFinish(block toolResultBlock) (contracts.BackendEvent, bool) {
	tool, open := p.calls.Finish(block.ToolUseID)
	if !open {
		return contracts.BackendEvent{}, false
	}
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
