package ai

import (
	"testing"
)

// providerStreamEventRejectionCase is one API and credential shape of TestProviderStreamEventObserverRejectionEndsTheStreamOnEveryAPI: run streams one
// reply under options and returns the final message.
type providerStreamEventRejectionCase struct {
	name  string
	shape string
	run   func(t *testing.T, options StreamOptions) *AssistantMessage
}
