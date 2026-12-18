package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// Pi agent-session.ts:1372-1392 passes the valid active names, so --no-tools reports selectedTools [] rather than system-prompt.ts:57's default list.
func TestSystemPromptRebuilderKeepsEmptyToolSelection(t *testing.T) {
	_, options := systemPromptRebuilder(t.TempDir(), t.TempDir(), true, Args{}, []string{})(nil, nil)
	if got := extension.NormalizeBuildSystemPromptOptions(options).SelectedTools; got == nil || len(got) != 0 {
		t.Fatalf("selectedTools = %#v, want []", got)
	}
}
