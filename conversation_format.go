package claude

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

const (
	conversationExtension = ".jsonl"
	conversationIDKey     = "sessionId"
)

type conversationFormat struct{}

func (conversationFormat) File(dir, token string) string {
	return filepath.Join(projectDirName(dir), token+conversationExtension)
}

func (conversationFormat) MessageID(line []byte) string {
	var entry struct {
		UUID string `json:"uuid"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return ""
	}
	return entry.UUID
}

func (conversationFormat) Rename(line []byte, token string) ([]byte, error) {
	fields, isObject := lineFields(line)
	if !isObject {
		return line, nil
	}
	if _, named := fields[conversationIDKey]; !named {
		return line, nil
	}
	encoded, err := json.Marshal(token)
	if err != nil {
		return nil, err
	}
	fields[conversationIDKey] = encoded
	return json.Marshal(fields)
}

func lineFields(line []byte) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	err := json.Unmarshal(line, &fields)
	return fields, err == nil
}

func projectDirName(dir string) string {
	return strings.Map(func(char rune) rune {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') {
			return char
		}
		return '-'
	}, dir)
}
