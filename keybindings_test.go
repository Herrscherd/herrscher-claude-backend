package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func referenceActions(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "reference-actions.md"))
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Action") || strings.HasPrefix(line, "| ---") {
			continue
		}
		action, _, _ := strings.Cut(strings.TrimPrefix(line, "| "), "|")
		actions = append(actions, strings.TrimSpace(action))
	}
	return actions
}

func TestDeclaredKeybindingActionsAreTheReferenceOnes(t *testing.T) {
	want := referenceActions(t)
	slices.Sort(want)
	got := slices.Sorted(slices.Values(backendDeclaration().Keybindings.Actions))
	if !slices.Equal(got, slices.Compact(want)) {
		t.Fatalf("declared actions = %v, want %v", got, want)
	}
}

func TestReferenceKeybindingsNameOnlyDeclaredActionsAndContexts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "reference-keybindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Bindings []struct {
			Context  string            `json:"context"`
			Bindings map[string]string `json:"bindings"`
		} `json:"bindings"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	declared := backendDeclaration().Keybindings
	for _, entry := range file.Bindings {
		if !slices.Contains(declared.Contexts, entry.Context) {
			t.Errorf("context %s is not declared", entry.Context)
		}
		for chord, action := range entry.Bindings {
			if !slices.Contains(declared.Actions, action) {
				t.Errorf("%s: action %s is not declared", chord, action)
			}
		}
	}
}
