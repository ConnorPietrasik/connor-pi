package nativeplatform

import "testing"

// native-platform.ts loads a helper only for x64 and arm64 (loadNativePlatformHelper). A Linux build has the X11
// clipboard helper and no platform helper: getNativeClipboard answers on linux when a display is set, and
// GetNativePlatformHelper answers nil on every host.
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
		name, goos, arch string
		getenv           func(string) string
		clipboard        bool
	}{
		{"linux amd64 with a display", "linux", "amd64", display, true},
		{"linux arm64 with a display", "linux", "arm64", display, true},
		{"linux without a display", "linux", "amd64", noDisplay, false},
		{"linux riscv64", "linux", "riscv64", display, false},
		{"linux arm", "linux", "arm", display, false},
		{"darwin arm64", "darwin", "arm64", noDisplay, false},
		{"windows amd64", "windows", "amd64", noDisplay, false},
		{"freebsd amd64", "freebsd", "amd64", display, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeClipboardFor(tc.goos, tc.arch, tc.getenv, load); (got != nil) != tc.clipboard {
				t.Errorf("clipboard = %v, want present %v", got, tc.clipboard)
			}
		})
	}
	if got := GetNativePlatformHelper(); got != nil {
		t.Errorf("GetNativePlatformHelper() = %v, want nil in a Linux build", got)
	}
}
