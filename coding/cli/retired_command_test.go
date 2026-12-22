package cli

import "testing"

func TestRetiredCommandRejectsRemovedCommands(t *testing.T) {
	for _, args := range [][]string{{"acp"}, {"acp", "install"}, {"resource"}} {
		if code := runRetiredCommand(args); code != 2 {
			t.Fatalf("runRetiredCommand(%v) = %d, want 2", args, code)
		}
	}
	if code := runRetiredCommand([]string{"models"}); code != -1 {
		t.Fatalf("runRetiredCommand(models) = %d, want -1", code)
	}
	if code := runRetiredCommand(nil); code != -1 {
		t.Fatalf("runRetiredCommand(nil) = %d, want -1", code)
	}
}