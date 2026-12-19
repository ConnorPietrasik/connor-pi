package ai

import (
	"reflect"
	"testing"
)

// resetDerivedVariants drops every held variant, as a process that has listed and looked up nothing holds none, and puts back what was held
// when the test ends.
func resetDerivedVariants(t *testing.T) {
	t.Helper()
	derivedVariants.Lock()
	listing, bundle, byKey, bySpec := derivedVariants.listing.Load(), derivedVariants.bundle.Load(), derivedVariants.byKey, derivedVariants.bySpec
	derivedVariants.listing.Store(nil)
	derivedVariants.bundle.Store(nil)
	derivedVariants.byKey, derivedVariants.bySpec = nil, nil
	derivedVariants.Unlock()
	t.Cleanup(func() {
		derivedVariants.Lock()
		derivedVariants.listing.Store(listing)
		derivedVariants.bundle.Store(bundle)
		derivedVariants.byKey, derivedVariants.bySpec = byKey, bySpec
		derivedVariants.Unlock()
	})
}

// oneString reports whether a and b are one string, the same bytes and not equal copies: the mark of one derivation.
func oneString(a, b string) bool {
	return len(a) == len(b) && reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// sameStrings reports whether a and b hold the very strings of one derivation: the same id, name and record bytes, not equal copies.
func sameStrings(a, b *GeneratedModel) bool {
	return oneString(a.ID, b.ID) && oneString(a.DisplayName, b.DisplayName) && oneString(a.Record, b.Record)
}

// A lookup before the first listing derives the one variant it names. The listing then takes that entry over: it lists the very strings the
// lookup derived, the lookup returns the listed element from then on, and nothing stays held beside the list.
func TestAVariantLookedUpBeforeTheListIsListedOnce(t *testing.T) {
	resetDerivedVariants(t)
	bundled := bundledOpenRouterModels()
	type early struct {
		spec  string
		entry *GeneratedModel
		value GeneratedModel
	}
	var looked []early
	for i := 0; i < len(bundled); i += 7 {
		for n, variant := range OpenRouterRoutingVariants {
			spec := "openrouter/" + bundled[i].ID + ":" + variant
			lookup := LookupModelExact
			if (i+n)%2 == 1 {
				lookup = LookupModel
			}
			entry, ok := lookup(spec)
			if !ok {
				t.Fatalf("no %s", spec)
			}
			looked = append(looked, early{spec, entry, *entry})
		}
	}
	if derivedVariants.bundle.Load() != nil {
		t.Fatal("a lookup built the whole list")
	}
	derivedVariants.RLock()
	singles := len(derivedVariants.byKey)
	derivedVariants.RUnlock()
	if singles != len(looked) {
		t.Fatalf("%d lookups hold %d variants", len(looked), singles)
	}
	shared := SharedOpenRouterRoutingVariants(bundled)
	listed := func(entry *GeneratedModel) bool {
		for i := range shared {
			if &shared[i] == entry {
				return true
			}
		}
		return false
	}
	for _, e := range looked {
		for name, lookup := range map[string]func(string) (*GeneratedModel, bool){"LookupModelExact": LookupModelExact, "LookupModel": LookupModel} {
			got, ok := lookup(e.spec)
			if !ok || !listed(got) {
				t.Fatalf("%s(%s) after the listing is not an element of the list", name, e.spec)
			}
			if !reflect.DeepEqual(*got, e.value) || !sameStrings(got, &e.value) {
				t.Fatalf("%s(%s) = %+v after the listing, %+v before it", name, e.spec, *got, e.value)
			}
		}
	}
	derivedVariants.RLock()
	singles = len(derivedVariants.byKey)
	derivedVariants.RUnlock()
	if singles != 0 {
		t.Fatalf("%d variants stay held beside the list", singles)
	}
}
