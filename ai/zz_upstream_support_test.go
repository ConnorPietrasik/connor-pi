package ai

import "testing"

// upstreamThinkingModel is a catalog model by "provider/id", for a test that needs the model the catalog ships.
func upstreamThinkingModel(t *testing.T, spec string) *Model {
	t.Helper()
	generated, ok := LookupModelExact(spec)
	if !ok {
		t.Fatalf("model %s is missing", spec)
	}
	return generated.ToModel()
}
