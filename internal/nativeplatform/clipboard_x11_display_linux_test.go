//go:build linux

package nativeplatform

import (
	"fmt"
	"os"
	"reflect"
	"testing"
)

// xcb_connect accepts explicit tcp/ transport, in addition to the ordinary host:display and local :display spellings.
func TestX11DisplayTransportPrefixes(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  x11Display
	}{
		{":3.1", x11Display{number: 3, screen: 1, local: true}},
		{"127.0.0.1:2", x11Display{host: "127.0.0.1", number: 2}},
		{"tcp/127.0.0.1:2", x11Display{host: "127.0.0.1", number: 2}},
		{"[::1]:2", x11Display{host: "::1", number: 2}},
		{"tcp/[::1]:2.3", x11Display{host: "::1", number: 2, screen: 3}},
		{"unix/:2", x11Display{host: "unix", number: 2, local: true}},
		{"host/unix:2", x11Display{host: "unix", number: 2, local: true}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := parseX11Display(tc.input)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("display = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestBlockedClipboardAuthorityProcessFixture(t *testing.T) {
	if os.Getenv("PIG_BLOCKED_CLIPBOARD_AUTHORITY") == "" {
		return
	}
	defer ShutdownClipboard()
	helper := GetNativeClipboard()
	if helper == nil {
		t.Fatal("native helper absent")
	}
	if _, available, err := helper.GetText(t.Context()); available || err != nil {
		t.Fatalf("blocked authority result: available=%v error=%v", available, err)
	}
	fmt.Println("passed")
}
