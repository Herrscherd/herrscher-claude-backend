package claude

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func oauthToken(getenv func(string) string, now time.Time) (string, error) {
	oauth, err := readOAuth(getenv)
	if err != nil {
		return "", err
	}
	return usableToken(oauth, now)
}

func TestEnvOAuthTokenIsReadBeforeTheCredentialsFile(t *testing.T) {
	getenv := func(name string) string {
		if name == oauthEnvName {
			return " " + testOAuthToken + " "
		}
		return ""
	}
	token, err := oauthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("oauthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}

func TestEnvOAuthTokenWinsOverAnExpiredCredentialsFile(t *testing.T) {
	dir := writeCredentials(t, testNow().Add(-time.Hour))
	getenv := func(name string) string {
		switch name {
		case oauthEnvName:
			return testOAuthToken
		case contracts.EnvClaudeConfigDir:
			return dir
		}
		return ""
	}
	token, err := oauthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("oauthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}

func TestBlankOAuthTokenFallsBackToTheCredentialsFile(t *testing.T) {
	dir := writeCredentials(t, testNow().Add(time.Hour))
	getenv := func(name string) string {
		switch name {
		case oauthEnvName:
			return "   "
		case contracts.EnvClaudeConfigDir:
			return dir
		}
		return ""
	}
	token, err := oauthToken(getenv, testNow())
	if err != nil {
		t.Fatalf("oauthToken: %v", err)
	}
	if token != testOAuthToken {
		t.Fatalf("token = %q, want %q", token, testOAuthToken)
	}
}
