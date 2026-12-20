package nativeplatform

import "testing"

// The X11 clipboard helper loads only for x64 and arm64 when a display is set; GetNativePlatformHelper answers nil.
func TestNativePlatformSelectionMatrix(t *testing.T) {
	loaded := &NativeClipboard{}
	load := func() *NativeClipboard { return loaded }
	display := func(key string) string {
		if key == "DISPLAY" {
			return ":0"
		}
		return ""
	}
	noDisplay := func(string) string { return "" }
	for _, tc := range []struct {
		name, arch string
		getenv           func(string) string
		clipboard        bool
	}{
		{"amd64 with a display", "amd64", display, true},
		{"arm64 with a display", "arm64", display, true},
		{"without a display", "amd64", noDisplay, false},
		{"riscv64", "riscv64", display, false},
		{"arm", "arm", display, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeClipboardFor(tc.arch, tc.getenv, load); (got != nil) != tc.clipboard {
				t.Errorf("clipboard = %v, want present %v", got, tc.clipboard)
			}
		})
	}
	if got := GetNativePlatformHelper(); got != nil {
		t.Errorf("GetNativePlatformHelper() = %v, want nil in a Linux build", got)
	}
}
