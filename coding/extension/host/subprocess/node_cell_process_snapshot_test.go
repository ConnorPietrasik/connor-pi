package subprocess

import (
	"errors"
	"slices"
	"testing"
)

func nodeCellProcessSnapshot(output func(string, ...string) ([]byte, error)) ([]byte, error) {
	return output("ps", "-axo", "pid=,command=")
}

func TestNodeCellProcessSnapshotUsesNativeCommand(t *testing.T) {
	want := "123 node /tmp/extension.mjs\n"
	got, err := nodeCellProcessSnapshot(func(name string, args ...string) ([]byte, error) {
		if name != "ps" || !slices.Equal(args, []string{"-axo", "pid=,command="}) {
			t.Fatalf("process command = %s %q", name, args)
		}
		return []byte(want), nil
	})
	if err != nil || string(got) != want {
		t.Fatalf("process snapshot = %q, %v; want %q", got, err, want)
	}
}

func TestNodeCellProcessSnapshotPropagatesFailure(t *testing.T) {
	want := errors.New("process enumeration denied")
	_, err := nodeCellProcessSnapshot(func(string, ...string) ([]byte, error) { return nil, want })
	if !errors.Is(err, want) {
		t.Errorf("enumeration error = %v, want %v", err, want)
	}
}
