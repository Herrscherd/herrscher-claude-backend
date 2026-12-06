package claude

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEnvOAuthTokenIsReadBeforeTheCredentialsFile(t *testing.T) {
	getenv := func(name string) string {
		if name == oauthTokenEnv {
			return " " + testOAuthToken + " "
		}
		return ""
	}
	token, err := readOAuthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("readOAuthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}

func TestEnvOAuthTokenWinsOverAnExpiredCredentialsFile(t *testing.T) {
	dir := writeCredentials(t, testNow().Add(-time.Hour))
	getenv := func(name string) string {
		switch name {
		case oauthTokenEnv:
			return testOAuthToken
		case contracts.EnvClaudeConfigDir:
			return dir
		}
		return ""
	}
	token, err := readOAuthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("readOAuthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}

func TestBlankOAuthTokenFallsBackToTheCredentialsFile(t *testing.T) {
	dir := writeCredentials(t, testNow().Add(time.Hour))
	getenv := func(name string) string {
		switch name {
		case oauthTokenEnv:
			return "   "
		case contracts.EnvClaudeConfigDir:
			return dir
		}
		return ""
	}
	token, err := readOAuthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("readOAuthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}
