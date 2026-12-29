package claude

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

var (
	_ backend.Compactor     = (*streamResponder)(nil)
	_ contracts.NoticeError = (*compactUnavailableError)(nil)
)

const (
	compactCommand        = "/compact"
	compactNote           = "Context compacted, its size after compaction is measured on the next turn."
	maxCompactReasonRunes = 200
)

type compactUnavailableError struct {
	cause error
}

func (e *compactUnavailableError) Error() string {
	return "claude compaction: " + e.cause.Error()
}

func (e *compactUnavailableError) Unwrap() error {
	return e.cause
}

func (e *compactUnavailableError) Notice() contracts.Notice {
	return contracts.Notice{
		Code: contracts.CodeCompactUnavailable,
		Args: []contracts.Arg{contracts.Text("Reason", compactReason(e.cause))},
	}
}

func (r *streamResponder) Compact(ctx context.Context, req backend.CompactRequest, onEvent func(backend.Event)) (backend.CompactResult, error) {
	r.turnMu.Lock()
	defer r.turnMu.Unlock()
	endTurn, err := r.beginApprovalTurn(ctx, req.Session.Language)
	if err != nil {
		return backend.CompactResult{}, &compactUnavailableError{cause: localizeTurnEnd(req.Session.Language, err)}
	}
	defer endTurn()
	turn, err := r.runTurn(ctx, compactMessage(req.Instruction), onEvent)
	if err != nil {
		return backend.CompactResult{}, &compactUnavailableError{cause: localizeTurnEnd(req.Session.Language, err)}
	}
	if turn.IsError {
		return backend.CompactResult{}, &compactUnavailableError{cause: errFromTurn(turn, turn.SessionID, errTurnReported.Error())}
	}
	return backend.CompactResult{
		Note:   compactNote,
		Notice: contracts.Notice{Code: contracts.CodeCompacted},
	}, nil
}

func compactMessage(instruction string) string {
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		return compactCommand
	}
	return compactCommand + " " + instruction
}

func compactReason(cause error) string {
	for line := range strings.SplitSeq(cause.Error(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return truncateRunes(line, maxCompactReasonRunes)
		}
	}
	return ""
}

func truncateRunes(text string, limit int) string {
	keep := 0
	count := 0
	for offset := range text {
		if count == limit-1 {
			keep = offset
		}
		count++
		if count > limit {
			return text[:keep] + "…"
		}
	}
	return text
}
