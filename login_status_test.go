package claude

import "testing"

func TestLoginStatusReadsTheLoggedInFlag(t *testing.T) {
	signed, err := loginStatus{}.SignedIn([]byte(`{"loggedIn": true, "authMethod": "claude.ai"}`))
	if err != nil || !signed {
		t.Fatalf("SignedIn = %v, %v; want true, nil", signed, err)
	}
	signed, err = loginStatus{}.SignedIn([]byte(`{"loggedIn": false}`))
	if err != nil || signed {
		t.Fatalf("SignedIn = %v, %v; want false, nil", signed, err)
	}
}

func TestLoginStatusRefusesOutputThatIsNotJSON(t *testing.T) {
	if _, err := (loginStatus{}).SignedIn([]byte("Logged in")); err == nil {
		t.Fatal("SignedIn accepted text that is not the JSON status")
	}
}

func TestDeclarationReadsTheClaudeLoginStatus(t *testing.T) {
	if backendDeclaration().LoginStatus == nil {
		t.Fatal("declaration has no login status reader, so the host would read the common text form")
	}
}
