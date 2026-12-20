package codingagent

// pi: packages/coding-agent/src/utils/clipboard.ts

import (
	"slices"
	"testing"
)

// isRemoteSession (clipboard.ts:11-13) is true for SSH_CONNECTION, SSH_CLIENT or MOSH_CONNECTION, and a remote session always emits
// OSC 52 after the local write (clipboard.ts:127-130). Pi's clipboard tests set only SSH_CONNECTION.
func TestCopyToClipboardEveryRemoteSessionVariableEmitsOSC52(t *testing.T) {
	for _, variable := range []string{"SSH_CONNECTION", "SSH_CLIENT", "MOSH_CONNECTION"} {
		t.Run(variable, func(t *testing.T) {
			f := newClipboardFixture(t, map[string]string{variable: "client server"})
			if err := f.copier.copy("hello"); err != nil {
				t.Fatal(err)
			}
			if len(f.run.calls) != 0 || f.out.String() != "\x1b]52;c;aGVsbG8=\x07" {
				t.Fatalf("calls = %v, OSC 52 = %q; want no commands and one OSC 52", f.run.calls, f.out)
			}
		})
	}
	f := newClipboardFixture(t, map[string]string{"DISPLAY": ":0"})
	if err := f.copier.copy("hello"); err != nil {
		t.Fatal(err)
	}
	if f.osc52Writes() != 0 {
		t.Fatal("a local session emitted OSC 52 after xclip succeeded")
	}
}

// Ports packages/coding-agent/test/clipboard.test.ts "PI_CLIPBOARD_OSC52=1 emits OSC 52 after a successful %s copy" (#10826, #10835, #10114): the variable makes the session remote, so the
// local write runs first (xclip) and one OSC 52 follows. Only the exact value "1" counts.
//
// mutation-checked: the mutant "PI_CLIPBOARD_OSC52 is ignored" fails every row.
func TestCopyToClipboardPIClipboardOSC52ForcesOSC52AfterTheLocalWrite(t *testing.T) {
	const osc52 = "\x1b]52;c;aGVsbG8=\x07"
	f := newClipboardFixture(t, map[string]string{"PI_CLIPBOARD_OSC52": "1", "DISPLAY": ":99"})
	if err := f.copier.copy("hello"); err != nil {
		t.Fatal(err)
	}
	if f.out.String() != osc52 {
		t.Fatalf("terminal output = %q, want one OSC 52 %q", f.out.String(), osc52)
	}
	if !slices.Equal(f.run.calls, []string{"xclip"}) || !slices.Equal(f.run.args[0], []string{"-selection", "clipboard"}) || *f.run.input[0] != "hello" {
		t.Fatalf("calls=%v args=%q, want xclip -selection clipboard with the text", f.run.calls, f.run.args)
	}
	for _, value := range []string{"", "0", "true", "yes", "2"} {
		t.Run("value "+value+" is not 1", func(t *testing.T) {
			f := newClipboardFixture(t, map[string]string{"PI_CLIPBOARD_OSC52": value, "DISPLAY": ":0"})
			if err := f.copier.copy("hello"); err != nil {
				t.Fatal(err)
			}
			if f.osc52Writes() != 0 {
				t.Fatalf("PI_CLIPBOARD_OSC52=%q emitted OSC 52", value)
			}
		})
	}
}