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

type modelFamilyFacts struct {
	description string
	role        string
}

var familyFacts = map[string]modelFamilyFacts{
	"opus":   {description: keyModelCapable},
	"sonnet": {description: keyModelFast},
	"haiku":  {description: keyModelSubagent, role: keyRoleSubagent},
}

func withModelFacts(spec contracts.ModelSpec, declaredID string) contracts.ModelSpec {
	family, ok := claudeFamily(declaredID)
	if !ok {
		return spec
	}
	facts, known := familyFacts[family]
	if !known {
		return spec
	}
	spec.Description = facts.description
	spec.Role = facts.role
	return spec
}

func claudeFamily(declaredID string) (string, bool) {
	rest, ok := strings.CutPrefix(declaredID, claudeIDPrefix)
	if !ok {
		return "", false
	}
	family, _, _ := strings.Cut(rest, "-")
	return family, true
}
