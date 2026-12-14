package tools

// pi: packages/durable/src/tools/index.ts

import (
	"encoding/json"
	"slices"
	"testing"
)

// packages/durable/src/tools/index.ts:21-25: CodingTools is the "coding-tools" extension with read, write, edit and
// bash in that order.
func TestCodingToolsAreReadWriteEditAndBashInOrder(t *testing.T) {
	if CodingTools.Name != "coding-tools" {
		t.Fatalf("extension name %q, want coding-tools", CodingTools.Name)
	}
	names := []string{}
	for _, tool := range CodingTools.Tools {
		names = append(names, tool.Name)
	}
	if want := []string{"read", "write", "edit", "bash"}; !slices.Equal(names, want) {
		t.Fatalf("tools %v, want %v", names, want)
	}
}

func TestWriteAndEditToolInputAndDetailsJSONShapes(t *testing.T) {
	for _, c := range []struct {
		name   string
		json   string
		decode func(string) (any, error)
	}{
		{"write input", `{"path":"a.txt","content":"hi"}`, func(s string) (any, error) { var v WriteToolInput; return v, json.Unmarshal([]byte(s), &v) }},
		{"edit input", `{"path":"a.txt","edits":[{"oldText":"a","newText":"b"},{"oldText":"c","newText":"d"}]}`, func(s string) (any, error) { var v EditToolInput; return v, json.Unmarshal([]byte(s), &v) }},
		{"edit details without a line", `{"diff":"-a\n+b","patch":"@@"}`, func(s string) (any, error) { var v EditToolDetails; return v, json.Unmarshal([]byte(s), &v) }},
		{"edit details with a line", `{"diff":"d","patch":"p","firstChangedLine":12}`, func(s string) (any, error) { var v EditToolDetails; return v, json.Unmarshal([]byte(s), &v) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			value, err := c.decode(c.json)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(value)
			if err != nil || string(encoded) != c.json {
				t.Fatalf("round trip = %s (err %v), want %s", encoded, err, c.json)
			}
		})
	}
	var input EditToolInput
	if err := json.Unmarshal([]byte(`{"path":"p","edits":[{"oldText":"x","newText":"y"}]}`), &input); err != nil || input.Path != "p" || len(input.Edits) != 1 || input.Edits[0].OldText != "x" || input.Edits[0].NewText != "y" {
		t.Fatalf("EditToolInput = %+v (err %v)", input, err)
	}
}
