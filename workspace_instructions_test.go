package claude

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestWorkspaceWritesNoInstructionsFileWithoutInstructions(t *testing.T) {
	dir := t.TempDir()
	prepareInto(t, dir, contracts.Workspace{})
	for _, name := range []string{instructionsFileName, userNotesFileName} {
		if _, err := os.Stat(filepath.Join(dir, claudeDirName, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s written for a workspace without instructions: %v", name, err)
		}
	}
}
