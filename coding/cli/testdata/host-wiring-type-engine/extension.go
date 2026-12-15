// Command host-wiring-type-engine computes a schema with a member of Type that the host's type engine runs (Pick), while its factory runs, and reports the keys it kept.
//
// The Go SDK sends the call to the host (the type.engine request), so the extension loads only when the pig binary that hosts it registered the engine.
package hostwiringtypeengine

import (
	"encoding/json"
	"maps"
	"os"
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func Extension() *sdk.Extension {
	ext := sdk.New("host-wiring-type-engine")
	picked := sdk.Type.Pick(
		sdk.Type.Object(sdk.NewOrderedObject("id", sdk.Type.String(), "name", sdk.Type.String(), "n", sdk.Type.Integer())),
		[]string{"id", "n"},
	)
	raw, err := json.Marshal(picked)
	if err != nil {
		panic(err)
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		panic(err)
	}
	keys := slices.Sorted(maps.Keys(schema.Properties))
	record, err := json.Marshal(struct {
		Event string   `json:"event"`
		Keys  []string `json:"keys"`
	}{"type_engine", keys})
	if err != nil {
		panic(err)
	}
	f, err := os.OpenFile(os.Getenv("WIRING_REPORT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	_, _ = f.Write(append(record, '\n'))
	_ = f.Close()
	return ext
}
