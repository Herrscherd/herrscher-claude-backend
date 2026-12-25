package claude

import (
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func writeInstructions(root *os.Root, instructions contracts.Instructions) error {
	if instructions.Persona == "" && instructions.User == nil {
		return nil
	}
	persona := instructions.Persona
	if instructions.User != nil {
		if err := workspace.WriteFile(root, filepath.Join(claudeDirName, userNotesFileName), []byte(*instructions.User)); err != nil {
			return err
		}
		persona += "\n\n" + userNotesImport + "\n"
	}
	return workspace.WriteFile(root, filepath.Join(claudeDirName, instructionsFileName), []byte(persona))
}
