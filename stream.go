package claude

import (
	"encoding/json"

	"github.com/Herrscherd/herrscher-backend-kit/prompt"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func streamBase(fields []string) []string {
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		switch field {
		case "-p", "--print", "--continue":
			continue
		}
		out = append(out, field)
	}
	if len(out) == 0 {
		return []string{backendKind}
	}
	return out
}

func withAddDirs(base []string, roots ...string) []string {
	out := append([]string{}, base...)
	for _, root := range roots {
		if root != "" {
			out = append(out, "--add-dir", root)
		}
	}
	return out
}

func withMCPConfig(base []string, env map[string]string) []string {
	path := env[envMCPConfig]
	if path == "" {
		return base
	}
	return append(append([]string{}, base...), "--mcp-config", path)
}

func turnContent(message contracts.Prompt) string {
	content := prompt.WithAttachments(message.Content, prompt.AttachedImage, message.Attachments)
	if isSlashCommand(message.Content) {
		return content
	}
	return withLanguage(message.Language, prompt.WithMemory(message.Context, content))
}

func userLine(text string) ([]byte, error) {
	msg := map[string]any{
		typeKey: wireUser,
		"message": map[string]any{
			"role":    wireUser,
			"content": text,
		},
	}
	encoded, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}
