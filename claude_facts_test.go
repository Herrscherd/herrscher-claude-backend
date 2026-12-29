package claude

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func registeredClaude(t *testing.T) plugin.Plugin {
	t.Helper()
	plugins := plugin.Default.Plugins()
	for index := range plugins {
		if plugins[index].Manifest.Kind == backendKind {
			return plugins[index]
		}
	}
	t.Fatalf("the claude plugin is not registered")
	return plugin.Plugin{}
}

func TestClaudeManifestDeclaresItsMakerAndAccess(t *testing.T) {
	manifest := registeredClaude(t).Manifest
	if manifest.Maker != "Anthropic" || manifest.Access != contracts.AccessBoth {
		t.Fatalf("maker %q, access %q; want Anthropic, both", manifest.Maker, manifest.Access)
	}
}

func TestClaudeManifestAndCatalogPassTheContractChecks(t *testing.T) {
	declared := registeredClaude(t)
	if err := contracts.ValidateManifestFacts(declared.Manifest); err != nil {
		t.Fatalf("manifest refused: %v", err)
	}
	specs := []contracts.ModelSpec{
		withModelFacts(contracts.ModelSpec{ID: "claude-opus-5-6"}, "claude-opus-5-6"),
		withModelFacts(contracts.ModelSpec{ID: "claude-sonnet-5-6"}, "claude-sonnet-5-6"),
		withModelFacts(contracts.ModelSpec{ID: "claude-haiku-5-5"}, "claude-haiku-5-5"),
	}
	if err := plugin.ValidateModelTexts(declared.Catalog, specs); err != nil {
		t.Fatalf("model texts refused by the real catalog: %v", err)
	}
}

func TestClaudeCatalogTranslatesEveryModelKeyInEnglishAndFrench(t *testing.T) {
	catalog, err := i18n.NewCatalog(nil, registeredClaude(t).Catalog)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	for _, key := range []string{keyModelCapable, keyModelFast, keyModelSubagent, keyRoleSubagent} {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := catalog.Message(lang, key, nil); err != nil {
				t.Fatalf("key %s in language %v: %v", key, lang, err)
			}
		}
	}
}

func TestClaudeModelFamilyCarriesItsCatalogKeys(t *testing.T) {
	cases := []struct {
		id, description, role string
	}{
		{"claude-opus-5-6", keyModelCapable, ""},
		{"claude-sonnet-5-6", keyModelFast, ""},
		{"claude-haiku-5-5", keyModelSubagent, keyRoleSubagent},
	}
	for _, c := range cases {
		spec := withModelFacts(contracts.ModelSpec{ID: c.id}, c.id)
		if spec.Description != c.description || spec.Role != c.role {
			t.Fatalf("%s: description %q, role %q; want %q, %q", c.id, spec.Description, spec.Role, c.description, c.role)
		}
	}
}

func TestClaudeModelOfAnUnknownFamilyCarriesNoText(t *testing.T) {
	for _, id := range []string{"claude-3-haiku-20240307", "custom-opus-1", ""} {
		spec := withModelFacts(contracts.ModelSpec{ID: id}, id)
		if spec.Description != "" || spec.Role != "" {
			t.Fatalf("%q: description %q, role %q; want none", id, spec.Description, spec.Role)
		}
	}
}

func TestClaudeDiscoveredModelCarriesItsFacts(t *testing.T) {
	spec, ok := specFromAPI(apiModel{ID: "claude-haiku-5-5", Type: nativeModelType}, contracts.RouteNative)
	if !ok || spec.Description != keyModelSubagent || spec.Role != keyRoleSubagent {
		t.Fatalf("discovered haiku: ok %v, description %q, role %q", ok, spec.Description, spec.Role)
	}
}

func TestClaudeLoginNamesTheSignedInAccount(t *testing.T) {
	login, ok := loginStatus{}.Login([]byte(`{"loggedIn":true,"email":"account@example.com"}`))
	if !ok || login != "account@example.com" {
		t.Fatalf("Login = %q, %v; want the account, true", login, ok)
	}
}

func TestClaudeLoginIsAbsentWhenSignedOutOrUnreadable(t *testing.T) {
	for _, output := range []string{
		`{"loggedIn":false,"email":"account@example.com"}`,
		`{"loggedIn":true}`,
		`not json`,
	} {
		if login, ok := (loginStatus{}).Login([]byte(output)); ok || login != "" {
			t.Fatalf("Login(%s) = %q, %v; want absent", output, login, ok)
		}
	}
}

var _ backend.LoginIdentityReader = loginStatus{}
