package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

// Ports system-one-shared.ts SystemOneRequest.images?: string[]: an absent member and an explicit [] are different wire bodies.
func TestSystemOneWireRequestImagesKeepAnExplicitEmptyList(t *testing.T) {
	absent := SystemOneWireRequest{State: "s"}.Body()
	if _, ok := absent["images"]; ok {
		t.Fatalf("a request without images carries an images member: %v", absent)
	}
	empty := SystemOneWireRequest{State: "s", Images: []string{}}
	body := empty.Body()
	if images, ok := body["images"].([]string); !ok || images == nil || len(images) != 0 {
		t.Fatalf("an explicit empty images list = %#v, want present and empty", body["images"])
	}
	encoded, err := json.Marshal(body["images"])
	if err != nil || string(encoded) != "[]" {
		t.Fatalf("images encodes as %s (%v), want []", encoded, err)
	}
	direct, err := json.Marshal(empty)
	if err != nil || !strings.Contains(string(direct), `"Images":[]`) {
		t.Fatalf("the request struct encodes as %s (%v), want an explicit empty Images", direct, err)
	}
}

// DetectCompat is the assets form with the opt-in header for every provider and host; a model sets its own
// imageInput in Compat to take another form.
func TestTypesafeSystemOneDetectCompatShapes(t *testing.T) {
	typesafe := ResolvedSystemOneCompat{ImageInput: SystemOneImageInputAssets, SendImageOptInHeader: true}
	for _, tc := range []struct {
		name  string
		model ClassifierModel
		want  ResolvedSystemOneCompat
	}{
		{"typesafe", ClassifierModel{Provider: "typesafe", BaseURL: "https://api.typesafe.ai"}, typesafe},
		{"unknown provider and host", ClassifierModel{Provider: "custom", BaseURL: "https://proxy.example/v1"}, typesafe},
	} {
		if got := typesafeSystemOneTransport.DetectCompat(tc.model); got != tc.want {
			t.Errorf("%s: DetectCompat = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
