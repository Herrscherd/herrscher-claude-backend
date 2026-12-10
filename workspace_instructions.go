package claude

import (
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func writeInstructions(root *os.Root, instructions contracts.Instructions) error {
	persona := instructions.Persona
	if instructions.User != nil {
		if err := writeWorkspaceFile(root, filepath.Join(claudeDirName, userNotesFileName), []byte(*instructions.User)); err != nil {
			return err
		}
		persona += "\n\n" + userNotesImport + "\n"
	}
	return writeWorkspaceFile(root, filepath.Join(claudeDirName, instructionsFileName), []byte(persona))
}
