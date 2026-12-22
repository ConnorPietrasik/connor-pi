package codingagent

import (
	"errors"
	"fmt"

)

func handleLogoutCommand(sc *SlashContext) error {
	providers, err := sc.LogoutProviders()
	if err != nil {
		return fmt.Errorf("Could not read stored credentials: %w", err)
	}
	if len(providers) == 0 {
		showStatusOrAppend(sc, "No stored credentials to remove. /logout only removes credentials saved in auth.json; environment variables and models.json config are unchanged.")
		return nil
	}
	provider, ok := sc.SelectAuthProvider("logout", providers, "")
	if !ok {
		return nil
	}
	if err := sc.Logout(provider.ID); err != nil {
		// upstream: interactive-mode.ts:6018-6023
		if _, ok := errors.AsType[*CredentialSynchronizationError](err); ok {
			return fmt.Errorf("Credentials removed for %s, but local model state could not be synchronized: %s", provider.Name, err.Error())
		}
		return fmt.Errorf("Logout failed: %w", err)
	}
	message := "Removed stored credentials for " + provider.Name + ". Environment variables and models.json config are unchanged."
	showStatusOrAppend(sc, message)
	return nil
}
