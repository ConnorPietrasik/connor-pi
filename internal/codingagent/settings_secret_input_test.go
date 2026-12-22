package codingagent

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

)

func TestMaskSecretInputSettingsRoundTrip(t *testing.T) {
	item := settingsSelectorRow(t, SettingsConfig{MaskSecretInput: true}, "mask-secret-input")
	if item.Label != "Mask secret input" || item.CurrentValue != "true" || !strings.Contains(item.Description, "Pi") || !strings.Contains(item.Description, "false") {
		t.Fatalf("setting metadata = %+v", item)
	}
	for _, value := range []string{"false", "true"} {
		sm := NewSettingsManager(t.TempDir(), t.TempDir())
		var reported []bool
		list := NewSettingsSelectorComponent(SettingsConfig{MaskSecretInput: value == "false"}, SettingsCallbacks{OnMaskSecretInputChange: func(enabled bool) {
			reported = append(reported, enabled)
			if err := sm.SetMaskSecretInput(enabled); err != nil {
				t.Fatal(err)
			}
		}}).GetSettingsList()
		list.SelectItem("mask-secret-input")
		list.HandleInput("\r")
		if len(reported) != 1 || strconv.FormatBool(reported[0]) != value {
			t.Fatalf("cycling reported %v, want [%s]", reported, value)
		}
		s := sm.Get()
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(encoded), `"maskSecretInput":`+value) {
			t.Fatalf("serialized settings = %s", encoded)
		}
		var restored Settings
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatal(err)
		}
		if strconv.FormatBool(restored.GetMaskSecretInput()) != value {
			t.Fatal("setting did not round trip")
		}
		sm.Reload()
		if strconv.FormatBool(sm.Get().GetMaskSecretInput()) != value {
			t.Fatal("setting was not persisted")
		}
	}
}


