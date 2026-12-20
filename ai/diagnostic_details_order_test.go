package ai

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/orderedjson"
)

func TestAssistantMessageDiagnosticKeepsTheDetailsOrderItWasReadIn(t *testing.T) {
	for _, text := range []string{
		`{"type":"x","timestamp":1,"details":{"z":1,"a":{"y":[{"q":1,"b":2}],"c":3},"m":"<&>"}}`,
		`{"type":"x","timestamp":1,"error":{"name":"Error","message":"m","code":7},"details":{}}`,
		`{"type":"x","timestamp":1}`,
	} {
		var diagnostic AssistantMessageDiagnostic
		if err := json.Unmarshal([]byte(text), &diagnostic); err != nil {
			t.Fatal(err)
		}
		encoded, err := orderedjson.Marshal(diagnostic)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != text {
			t.Errorf("round trip of %s = %s", text, encoded)
		}
		copied := cloneDiagnostics([]AssistantMessageDiagnostic{diagnostic})
		if again, _ := orderedjson.Marshal(copied[0]); string(again) != text {
			t.Errorf("clone of %s = %s", text, again)
		}
	}
}
