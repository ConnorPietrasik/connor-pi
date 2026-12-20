package codingagent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	"github.com/Pi-in-Go/PiG/ai"
)

// interactiveCatalogStore blocks a models-store read for one provider until
// release runs, reporting the read's context on started first.
type interactiveCatalogStore struct {
	*ai.InMemoryModelsStore
	release      chan struct{}
	started      chan context.Context
	ignoreCancel bool
	readError    error
	// providerID is the provider whose read holds; "radius" when empty.
	providerID string
}

func (s *interactiveCatalogStore) Read(ctx context.Context, providerID string) (*ai.ModelsStoreEntry, error) {
	if providerID == cmp.Or(s.providerID, "radius") {
		s.started <- ctx
		if s.ignoreCancel {
			<-s.release
		} else {
			select {
			case <-s.release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if s.readError != nil {
			return nil, s.readError
		}
	}
	return s.InMemoryModelsStore.Read(ctx, providerID)
}

// storedPickerModel is a stored chat model record for picker tests.
func storedPickerModel(id, name string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"name":%q,"provider":"radius","api":"pi-messages","baseUrl":"https://local.invalid/v1","input":["text"],"contextWindow":1000,"maxTokens":50}`, id, name))
}
