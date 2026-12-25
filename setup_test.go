package claude

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-backend-kit/assets"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
)

type setupShell struct {
	reply string
	err   error
	stdin []string
	calls []string
}

func (s *setupShell) command(_ context.Context, stdin string, argv ...string) ([]byte, error) {
	s.calls = append(s.calls, strings.Join(argv, " "))
	s.stdin = append(s.stdin, stdin)
	return []byte(s.reply), s.err
}

type setupSite struct {
	url    string
	header http.Header
	err    error
	status int
}

func (s *setupSite) getJSON(_ context.Context, url string, header http.Header, _ any) (int, error) {
	s.url, s.header = url, header
	return s.status, s.err
}

func TestTheRegisteredSetupIsValid(t *testing.T) {
	plugins := contracts.Default.Plugins()
	found := false
	for index := range plugins {
		if plugins[index].Manifest.Kind != backendKind {
			continue
		}
		found = plugins[index].Setup != nil
		if err := contracts.ValidateSetup(&plugins[index]); err != nil {
			t.Fatalf("ValidateSetup = %v, want nil", err)
		}
	}
	if !found {
		t.Fatal("the plugin registers no setup")
	}
	i18ntest.Check(t, assets.Folder{Files: setupFiles, Name: "setup"})
}

func TestSetupLoginReadsTheAccountOfTheCLI(t *testing.T) {
	broken := errors.New("exit status 1")
	cases := map[string]struct {
		shell setupShell
		want  contracts.SetupResult
	}{
		"subscription": {setupShell{reply: `{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}`}, contracts.SetupResult{State: contracts.SetupSignedIn, Name: "max"}},
		"no plan":      {setupShell{reply: `{"loggedIn":true,"authMethod":"console"}`}, contracts.SetupResult{State: contracts.SetupSignedIn, Name: "console"}},
		"signed out":   {setupShell{reply: `{"loggedIn":false}`, err: broken}, contracts.SetupResult{State: contracts.SetupSignedOut}},
		"no CLI":       {setupShell{err: &exec.Error{Name: backendKind, Err: exec.ErrNotFound}}, contracts.SetupResult{State: contracts.SetupCommandMissing, Name: backendKind}},
		"not JSON":     {setupShell{reply: "oops", err: broken}, contracts.SetupResult{Err: broken}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := checkSetupLogin(t.Context(), contracts.SetupProbe{Command: tc.shell.command})
			if got.State != tc.want.State || got.Name != tc.want.Name || !errors.Is(got.Err, tc.want.Err) {
				t.Fatalf("check = %+v, want %+v", got, tc.want)
			}
			if len(tc.shell.calls) != 1 || tc.shell.calls[0] != "claude auth status --json" {
				t.Fatalf("commands = %q, want the status alone", tc.shell.calls)
			}
		})
	}
	if got := checkSetupLogin(t.Context(), contracts.SetupProbe{Command: (&setupShell{reply: "oops"}).command}); got.Err == nil {
		t.Fatalf("check = %+v, want the unreadable status reported", got)
	}
}

func TestSetupKeyIsCheckedAgainstTheAPI(t *testing.T) {
	cases := map[string]struct {
		site setupSite
		key  string
		want contracts.SetupState
		err  error
	}{
		"accepted":  {site: setupSite{status: http.StatusOK}, key: "sk-ant-good", want: contracts.SetupKeyAccepted},
		"refused":   {site: setupSite{status: http.StatusUnauthorized}, key: "sk-ant-bad", want: contracts.SetupKeyRefused},
		"forbidden": {site: setupSite{status: http.StatusForbidden}, key: "sk-ant-bad", want: contracts.SetupKeyRefused},
		"outage":    {site: setupSite{status: http.StatusBadGateway}, key: "sk-ant-good", err: contracts.ErrSetupStatus},
		"empty":     {key: " ", want: contracts.SetupKeyEmpty},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := checkSetupKey(t.Context(), contracts.SetupProbe{Values: map[string]string{setupFieldKey: tc.key}, GetJSON: tc.site.getJSON})
			if got.State != tc.want || !errors.Is(got.Err, tc.err) {
				t.Fatalf("check = %+v, want state %d, err %v", got, tc.want, tc.err)
			}
			if tc.want == contracts.SetupKeyEmpty {
				return
			}
			if tc.site.url != "https://api.anthropic.com/v1/models" || tc.site.header.Get("X-Api-Key") != tc.key || tc.site.header.Get("Anthropic-Version") == "" {
				t.Fatalf("asked %s with %v", tc.site.url, tc.site.header)
			}
		})
	}
}

func TestSetupTrialAsksThePromptOnce(t *testing.T) {
	if got := strings.Join(setupDeclaration().Trial("hi"), " "); got != "claude -p hi" {
		t.Fatalf("trial = %q", got)
	}
}
