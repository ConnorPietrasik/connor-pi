package cli

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
)

func TestHeadlessFlagBindingSharesReferenceAndWireValues(t *testing.T) {
	values := map[string]any{"enabled": true, "disabled": false, "empty": "", "configured": "cli-value"}
	runner := inproc.NewRunner(nil, t.TempDir())
	bridge := subprocess.NewUIBridge(func() {})
	coding.BindSessionExtensionActions(runner, bridge, func() *coding.Session { return nil }, extension.ContextActions{
		GetFlagValue: func(name string) any { return values[name] },
	}, nil)
	ctx := extension.FromContext(runner.DispatchContext(t.Context()))
	for _, tc := range []struct{ name, wire string }{
		{"enabled", `{"value":true}`}, {"disabled", `{"value":false}`}, {"empty", `{"value":""}`}, {"configured", `{"value":"cli-value"}`}, {"missing", `{"value":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ctx.GetFlagValue(tc.name); got != values[tc.name] {
				t.Fatalf("reference value = %#v", got)
			}
			args, err := json.Marshal(map[string]string{"name": tc.name})
			if err != nil {
				t.Fatal(err)
			}
			result, err := bridge.HandleCall("flags", &subprocess.CallPayload{Method: "getFlag", Args: args})
			if err != nil {
				t.Fatal(err)
			}
			if string(result.Result) != tc.wire {
				t.Fatalf("wire value = %s; want %s", result.Result, tc.wire)
			}
		})
	}
}
