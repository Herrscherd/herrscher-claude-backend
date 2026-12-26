package claude

import (
	"errors"
	"slices"
	"strings"
)

const effortFlag = "--effort"

// ErrUnknownEffort is returned when the effort setting names no level the claude CLI accepts.
var ErrUnknownEffort = errors.New("effort must be one of low, medium, high, xhigh or max")

func cliEfforts() []string {
	return []string{"low", "medium", "high", "xhigh", "max"}
}

func checkEffort(effort string) error {
	if effort == "" || slices.Contains(cliEfforts(), effort) {
		return nil
	}
	return ErrUnknownEffort
}

func withEffortFlag(argv []string, effort string) []string {
	if effort == "" || hasEffortFlag(argv) {
		return argv
	}
	return append(slices.Clone(argv), effortFlag, effort)
}

func hasEffortFlag(argv []string) bool {
	for _, field := range argv {
		if field == effortFlag || strings.HasPrefix(field, effortFlag+"=") {
			return true
		}
	}
	return false
}

func oneShotCommand(cfg Config) string {
	return strings.Join(withEffortFlag(strings.Fields(cfg.Cmd), cfg.Effort), " ")
}
