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
	facts := factsOfFamily(family)
	if facts.description == "" {
		return spec
	}
	spec.Description = facts.description
	spec.Role = facts.role
	return spec
}

type modelFamilyFacts struct {
	description string
	role        string
}

func factsOfFamily(family string) modelFamilyFacts {
	switch family {
	case "opus":
		return modelFamilyFacts{description: keyModelCapable}
	case "sonnet":
		return modelFamilyFacts{description: keyModelFast}
	case "haiku":
		return modelFamilyFacts{description: keyModelSubagent, role: keyRoleSubagent}
	}
	return modelFamilyFacts{}
}

func claudeFamily(declaredID string) (string, bool) {
	rest, ok := strings.CutPrefix(declaredID, claudeIDPrefix)
	if !ok {
		return "", false
	}
	family, _, _ := strings.Cut(rest, "-")
	return family, true
}
