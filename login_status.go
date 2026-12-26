package claude

import (
	"encoding/json"
	"fmt"
)

type authStatus struct {
	AuthMethod       string `json:"authMethod"`
	SubscriptionType string `json:"subscriptionType"`
	LoggedIn         bool   `json:"loggedIn"`
	Email            string `json:"email"`
}

type loginStatus struct{}

func (loginStatus) SignedIn(output []byte) (bool, error) {
	var status authStatus
	if err := json.Unmarshal(output, &status); err != nil {
		return false, fmt.Errorf("parse claude auth status: %w", err)
	}
	return status.LoggedIn, nil
}

func (loginStatus) Login(output []byte) (string, bool) {
	var status authStatus
	if err := json.Unmarshal(output, &status); err != nil || !status.LoggedIn || status.Email == "" {
		return "", false
	}
	return status.Email, true
}
