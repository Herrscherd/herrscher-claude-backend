package claude

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	keyModelCapable  = "claude.model.capable"
	keyModelFast     = "claude.model.fast"
	keyModelSubagent = "claude.model.subagent"
	keyRoleSubagent  = "claude.role.subagent"
)

func withModelFacts(spec contracts.ModelSpec, declaredID string) contracts.ModelSpec {
	family, ok := claudeFamily(declaredID)
	if !ok {
		return spec
	}
	description, role := factsOfFamily(family)
	if description == "" {
		return spec
	}
	spec.Description = description
	spec.Role = role
	return spec
}

func factsOfFamily(family string) (description, role string) {
	switch family {
	case "opus":
		return keyModelCapable, ""
	case "sonnet":
		return keyModelFast, ""
	case "haiku":
		return keyModelSubagent, keyRoleSubagent
	}
	return "", ""
}

func claudeFamily(declaredID string) (string, bool) {
	rest, ok := strings.CutPrefix(declaredID, claudeIDPrefix)
	if !ok {
		return "", false
	}
	family, _, _ := strings.Cut(rest, "-")
	return family, true
}
