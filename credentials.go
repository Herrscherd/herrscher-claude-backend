package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	oauthEnvName            = "CLAUDE_CODE_OAUTH_TOKEN"
	credentialsFileName     = ".credentials.json"
	nativeConfigDirName     = ".claude"
	credentialsMaxBodyBytes = 1 << 20
)

var (
	errNoOAuthLogin         = newCatalogError(i18n.English, keyUsageNoLogin, nil)
	errOAuthExpired         = newCatalogError(i18n.English, keyUsageExpired, nil)
	errCredentialsMalformed = newCatalogError(i18n.English, keyUsageLoginFile, nil)
)

type credentialsFile struct {
	ClaudeAiOauth *oauthCredentials `json:"claudeAiOauth"`
}

type oauthCredentials struct {
	AccessToken      string `json:"accessToken"`
	ExpiresAt        int64  `json:"expiresAt"`
	SubscriptionType string `json:"subscriptionType"`
	RateLimitTier    string `json:"rateLimitTier"`
	renewedAt        time.Time
}

func probeGetenv(access contracts.ProbeAccess) func(string) string {
	if access.Getenv == nil {
		return os.Getenv
	}
	return access.Getenv
}

func accountConfigDir(getenv func(string) string) string {
	if dir := strings.TrimSpace(getenv(envClaudeConfigDir)); dir != "" {
		return dir
	}
	home := strings.TrimSpace(getenv("HOME"))
	if home == "" {
		return ""
	}
	return filepath.Join(home, nativeConfigDirName)
}

func readOAuth(getenv func(string) string) (oauthCredentials, error) {
	if token := strings.TrimSpace(getenv(oauthEnvName)); token != "" {
		return oauthCredentials{AccessToken: token}, nil
	}
	dir := accountConfigDir(getenv)
	if dir == "" {
		return oauthCredentials{}, fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errNoOAuthLogin)
	}
	credentials, modTime, err := readCredentials(filepath.Join(dir, credentialsFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return oauthCredentials{}, fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errNoOAuthLogin)
	}
	if err != nil {
		return oauthCredentials{}, limitsUnavailable(err)
	}
	if credentials.ClaudeAiOauth == nil {
		return oauthCredentials{}, fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errNoOAuthLogin)
	}
	oauth := *credentials.ClaudeAiOauth
	oauth.renewedAt = modTime
	return oauth, nil
}

func usableToken(oauth oauthCredentials, now time.Time) (string, error) {
	token := strings.TrimSpace(oauth.AccessToken)
	if token == "" {
		return "", fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errNoOAuthLogin)
	}
	if oauth.ExpiresAt > 0 && !now.Before(time.UnixMilli(oauth.ExpiresAt)) {
		return "", fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errOAuthExpired)
	}
	return token, nil
}

func readCredentials(path string) (credentialsFile, time.Time, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return credentialsFile{}, time.Time{}, fmt.Errorf("open claude credentials directory: %w", err)
	}
	defer closeAndLog(root)
	file, err := root.Open(filepath.Base(path))
	if err != nil {
		return credentialsFile{}, time.Time{}, fmt.Errorf("open claude credentials: %w", err)
	}
	defer closeAndLog(file)
	info, err := file.Stat()
	if err != nil {
		return credentialsFile{}, time.Time{}, fmt.Errorf("stat claude credentials: %w", err)
	}
	var credentials credentialsFile
	if json.NewDecoder(io.LimitReader(file, credentialsMaxBodyBytes)).Decode(&credentials) != nil {
		return credentialsFile{}, time.Time{}, errCredentialsMalformed
	}
	return credentials, info.ModTime(), nil
}
