package claude

import (
	"encoding/json"
	"fmt"
)

type loginStatus struct{}

func (loginStatus) SignedIn(output []byte) (bool, error) {
	var status struct {
		LoggedIn bool `json:"loggedIn"`
	}
	if err := json.Unmarshal(output, &status); err != nil {
		return false, fmt.Errorf("parse claude auth status: %w", err)
	}
	return status.LoggedIn, nil
}
