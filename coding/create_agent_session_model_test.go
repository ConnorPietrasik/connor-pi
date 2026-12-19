package coding

import (
	"errors"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"slices"
	"testing"
)

func TestCreateAgentSessionFromServicesNeedsServices(t *testing.T) {
	if _, err := CreateAgentSessionFromServices(CreateAgentSessionFromServicesOptions{}); !errors.Is(err, ErrNoServices) {
		t.Fatalf("without services = %v, want ErrNoServices", err)
	}
}

// sdk.ts:259-295: the tools allowlist restricts the registered tools, not only the active ones, and the +name/-name entries of the tools option stay
// applied when the defaultTools setting reloads, so a tool the option removed is not re-added by the setting.
func TestCreateAgentSessionFromServicesCarriesTheToolSelectionIntoTheSession(t *testing.T) {
	other := registryTool("other_tool", "Other Tool", "An SDK tool outside the allowlist", "")
	allowlisted, err := sessionFromServices(t, nil, CreateAgentSessionFromServicesOptions{Tools: []string{"read"}, CustomTools: []extension.ToolDefinition{other}})
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedToolNames(allowlisted); !slices.Equal(got, []string{"read"}) {
		t.Errorf("allowlist registers %v, want [read]", got)
	}

	session, err := sessionFromServices(t, []string{"grep"}, CreateAgentSessionFromServicesOptions{Tools: []string{"-read"}})
	if err != nil {
		t.Fatal(err)
	}
	bindRegistryPort(t, session)
	writeRegistryPortSettings(t, session, map[string]any{"defaultTools": []string{"grep", "read"}})
	reloadRegistryPort(t, session)
	if got := sortedActiveNames(session); !slices.Equal(got, []string{"grep"}) {
		t.Errorf("after the setting adds read, active = %v, want [grep]: -read stays applied", got)
	}
}
