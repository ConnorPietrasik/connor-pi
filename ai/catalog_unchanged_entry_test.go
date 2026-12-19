package ai

import (
	"bytes"
	"testing"
)

// A built-in model that is exactly what its catalog entry makes is encoded as its record without encoding it or decoding the record: DeepEqual with the
// entry's typed model decides it. Every listed entry, the bundled models and the D199 variants, takes that path, and the record it emits is the one the
// encoding path emits: unchangedBundledRecord reports a model unchanged only when it equals the entry's typed model, so what the encoding path would emit
// for the model is what it emits for the entry, which this test checks for all of them.
func TestEveryListedCatalogEntryIsRecognizedAndEncodesAsItsRecord(t *testing.T) {
	if len(GeneratedModels) == 0 {
		t.Skip("the built-in catalog is empty in this fork")
	}
	entries := listedCatalogEntries()
	if len(entries) <= len(GeneratedModels) {
		t.Fatalf("the listed catalog holds %d entries and the bundled one %d: no D199 variants", len(entries), len(GeneratedModels))
	}
	clearCatalogRecordBaselines()
	for i := range entries {
		model := entries[i].ToModel()
		record, unchanged := unchangedBundledRecord(model)
		if !unchanged || record != entries[i].Record {
			t.Fatalf("entry %s/%s: unchanged %t, record is the entry's %t", entries[i].Provider, entries[i].ID, unchanged, record == entries[i].Record)
		}
		fast, ok, err := CatalogModelJSON(model)
		if err != nil || !ok {
			t.Fatalf("entry %s/%s: ok %t, %v", entries[i].Provider, entries[i].ID, ok, err)
		}
		encoded, err := marshalCatalogModelByEncoding(model)
		if err != nil {
			t.Fatalf("entry %s/%s by encoding: %v", entries[i].Provider, entries[i].ID, err)
		}
		if !bytes.Equal(fast, encoded) || string(fast) != ResolveCatalogRecord(entries[i].Record) {
			t.Fatalf("entry %s/%s: the entry path emits\n%s\nthe encoding path\n%s\nthe record is\n%s", entries[i].Provider, entries[i].ID, fast, encoded, ResolveCatalogRecord(entries[i].Record))
		}
	}
}

// catalogFamilyEntries is one entry of each API kind the bundled catalog holds that satisfies has, in the order the kinds first appear in the catalog: the
// provider families are read from the data, not listed.
func catalogFamilyEntries(has func(*GeneratedModel) bool) []*GeneratedModel {
	seen := map[API]bool{}
	var picked []*GeneratedModel
	for i := range GeneratedModels {
		entry := &GeneratedModels[i]
		if seen[entry.API] || !has(entry) {
			continue
		}
		seen[entry.API] = true
		picked = append(picked, entry)
	}
	return picked
}

// A model with a record that no entry holds (an extension provider's registered model, a models store record) is never recognized.
func TestModelOfNoEntryTakesTheEncodingPath(t *testing.T) {
	record := ExtensionModelRecord([]byte(`{"id":"ext-1","name":"Ext One","reasoning":false,"input":["text"],"cost":{"input":1,"output":2,"cacheRead":0,"cacheWrite":0},"contextWindow":1000,"maxTokens":100}`), API("openai-completions"), "ext", "https://ext.example/v1")
	if record == "" {
		t.Fatal("no record")
	}
	model := (&GeneratedModel{Record: record}).ToModel()
	model.ID, model.DisplayName = "ext-1", "Ext One"
	if _, unchanged := unchangedBundledRecord(model); unchanged {
		t.Fatal("a model of no entry was recognized")
	}
	got, ok, err := CatalogModelJSON(model)
	if err != nil || !ok {
		t.Fatalf("ok %t, %v", ok, err)
	}
	encoded, err := marshalCatalogModelByEncoding(model)
	if err != nil || !bytes.Equal(got, encoded) {
		t.Fatalf("got\n%s\nby encoding\n%s (%v)", got, encoded, err)
	}
}
