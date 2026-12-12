package ai_test

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// wireDifference says how two bodies differ, or "" when the bytes are equal.
func wireDifference(got, want string) string {
	if got == want {
		return ""
	}
	kind := "more than member order differs"
	var x, y any
	if json.Unmarshal([]byte(got), &x) == nil && json.Unmarshal([]byte(want), &y) == nil && reflect.DeepEqual(x, y) {
		kind = "member order differs"
	}
	at := 0
	for at < len(got) && at < len(want) && got[at] == want[at] {
		at++
	}
	from := max(0, at-40)
	return fmt.Sprintf("%s, first at byte %d:\n PiG ..%.140s\n Pi  ..%.140s\n PiG body %s\n Pi  body %s", kind, at, got[from:], want[from:], got, want)
}
