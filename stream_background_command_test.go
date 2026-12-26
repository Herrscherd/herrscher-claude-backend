package claude

import (
	"encoding/json"
	"testing"
)

func TestTheCommandOfABackgroundCallEndsWithAnAmpersand(t *testing.T) {
	for name, tc := range map[string]struct{ input, want string }{
		"background":           {`{"command":"go test ./...","run_in_background":true}`, "go test ./... &"},
		"background, trailing": {`{"command":"go test ./...\n","run_in_background":true}`, "go test ./... &"},
		"foreground":           {`{"command":"go test ./...","run_in_background":false}`, "go test ./..."},
		"unsaid":               {`{"command":"go test ./..."}`, "go test ./..."},
		"not a boolean":        {`{"command":"go test ./...","run_in_background":"yes"}`, "go test ./..."},
		"empty":                {`{"command":"","run_in_background":true}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := readToolInput("Bash", json.RawMessage(tc.input)).command; got != tc.want {
				t.Fatalf("command = %q, want %q", got, tc.want)
			}
		})
	}
}
