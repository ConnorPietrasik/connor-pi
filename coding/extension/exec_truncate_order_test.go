package extension

import (
	"reflect"
	"testing"
)

func TestTruncateStopOrderClosesBeforeKill(t *testing.T) {
	var events []string
	stopOnTruncationOrder(
		func() { events = append(events, "close-stdout") },
		func() { events = append(events, "close-stderr") },
		func() { events = append(events, "kill") },
	)
	want := []string{"close-stdout", "close-stderr", "kill"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("truncation order = %v, want %v", events, want)
	}
}
