//go:build linux

package nativeplatform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Pi linux-platform-x11.c:185 delegates to xcb_connect, whose parser (libxcb 1.15 xcb_util.c:176 and :186) reads the display and screen with C strtoul
// into an int: leading white space and a sign are accepted, a minus negates modulo 2^64, an overflow saturates at ULONG_MAX, and the int keeps the low
// 32 bits. Local display numbers name Unix sockets; a network display's port is the low 16 bits of 6000 plus the number (xcb_util.c:244). The rows are
// what xcb_parse_display returns for each spelling on libxcb 1.16 and later.
func TestX11DisplayNumbersParseAsXcbDoes(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  x11Display
	}{
		{":59535", x11Display{number: 59535, local: true}},
		{":60000", x11Display{number: 60000, local: true}},
		{"unix/:65536.2", x11Display{host: "unix", number: 65536, screen: 2, local: true}},
		{"localhost:59536", x11Display{host: "localhost", number: 59536}},
		{"tcp/localhost:60000", x11Display{host: "localhost", number: 60000}},
		{"[::1]:60000", x11Display{host: "::1", number: 60000}},
		{": 1", x11Display{number: 1, local: true}},
		{":\t1", x11Display{number: 1, local: true}},
		{":+1", x11Display{number: 1, local: true}},
		{":01", x11Display{number: 1, local: true}},
		{":-1", x11Display{number: -1, local: true}},
		{":1.+2", x11Display{number: 1, screen: 2, local: true}},
		{":1. 2", x11Display{number: 1, screen: 2, local: true}},
		{":1.\v2", x11Display{number: 1, screen: 2, local: true}},
		{":1.-1", x11Display{number: 1, screen: -1, local: true}},
		{":4294967297", x11Display{number: 1, local: true}},
		{":2147483648", x11Display{number: -2147483648, local: true}},
		{":-2147483649", x11Display{number: 2147483647, local: true}},
		{":18446744073709551615", x11Display{number: -1, local: true}},
		{":18446744073709551616", x11Display{number: -1, local: true}},
		{":-18446744073709551616", x11Display{number: -1, local: true}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := parseX11Display(tc.input)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("display=%+v error=%v, want %+v", got, err, tc.want)
			}
		})
	}
	for _, input := range []string{":", ":1 ", ":0x1", ":1.", ":1.2 ", ":1.0x", "host:1.0.0", "unix:invalid", ":+", ": -", "unix:-1", "unix:60000.-1", "unix:0", "unix:1.2"} {
		t.Run("reject "+input, func(t *testing.T) {
			if got, err := parseX11Display(input); err == nil {
				t.Fatalf("xcb_parse_display rejects %q, PiG accepted %+v", input, got)
			}
		})
	}
}

// x11OpenOracle is Pi's open_clipboard connection sequence (linux-platform-x11.c:184-189) against the system libxcb: it prints the root window of the
// screen Pi selects, or "error" where Pi's open_clipboard returns false.
const x11OpenOracle = `#include <stdio.h>
#include <xcb/xcb.h>

int main(void) {
    int screen_number = 0;
    xcb_connection_t* connection = xcb_connect(0, &screen_number);
    if (xcb_connection_has_error(connection)) {
        puts("error");
        xcb_disconnect(connection);
        return 0;
    }
    xcb_screen_iterator_t screens = xcb_setup_roots_iterator(xcb_get_setup(connection));
    while (screen_number-- > 0 && screens.rem) xcb_screen_next(&screens);
    if (!screens.rem) puts("error");
    else printf("root %u\n", screens.data->root);
    xcb_disconnect(connection);
    return 0;
}
`

// xcbOracleFlags links the oracle against pkg-config's libxcb, which must be 1.16 or later.
func xcbOracleFlags(t *testing.T) []string {
	t.Helper()
	const hint = "the X11 display oracle needs libxcb 1.16 or later; run automation/ci/build-libxcb.sh and set the PKG_CONFIG_PATH it prints"
	if output, err := exec.CommandContext(t.Context(), "pkg-config", "--atleast-version=1.16", "xcb").CombinedOutput(); err != nil {
		t.Fatalf("pkg-config --atleast-version=1.16 xcb: %v %s(%s)", err, output, hint)
	}
	pkgConfig := func(arguments ...string) string {
		output, err := exec.CommandContext(t.Context(), "pkg-config", append(arguments, "xcb")...).Output()
		if err != nil {
			t.Fatalf("pkg-config %v xcb: %v", arguments, err)
		}
		return strings.TrimSpace(string(output))
	}
	return append(strings.Fields(pkgConfig("--cflags", "--libs")), "-Wl,-rpath,"+pkgConfig("--variable=libdir"))
}

// pigX11Root is the root window PiG's openX11Clipboard creates its window on for DISPLAY=spelling, or "error" with the reason.
func pigX11Root(ctx context.Context, spelling string) (string, error) {
	display, err := parseX11Display(spelling)
	if err != nil {
		return "error", err
	}
	connection, err := dialX11(ctx, display)
	if err != nil {
		return "error", err
	}
	defer func() { _ = connection.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err = connection.SetDeadline(deadline); err != nil {
			return "error", err
		}
	}
	_, root, err := setupX11(connection, display)
	if err != nil {
		return "error", err
	}
	return fmt.Sprintf("root %d", root), nil
}

// The rows are xcb_parse_display on libxcb 1.17.
func TestX11SocketPathDisplaysParseAsXcbDoes(t *testing.T) {
	directory := t.TempDir()
	socket := filepath.Join(directory, "X0")
	dotted := filepath.Join(directory, "X.1")
	lettered := filepath.Join(directory, "Xs")
	for _, name := range []string{socket, dotted, lettered} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		input string
		want  x11Display
	}{
		{socket, x11Display{socket: socket, local: true}},
		{"unix:" + socket, x11Display{socket: socket, local: true}},
		{socket + ".2", x11Display{socket: socket, screen: 2, local: true}},
		{"unix:" + socket + ".19", x11Display{socket: socket, screen: 19, local: true}},
		{socket + ".2147483647", x11Display{socket: socket, screen: 2147483647, local: true}},
		{dotted, x11Display{socket: dotted, local: true}},
		{dotted + ".3", x11Display{socket: dotted, screen: 3, local: true}},
		{socket + ".9", x11Display{socket: socket, screen: 9, local: true}},
		{lettered + ".2", x11Display{socket: lettered, screen: 2, local: true}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := parseX11Display(tc.input)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("display=%+v error=%v, want %+v", got, err, tc.want)
			}
		})
	}
	for _, input := range []string{
		socket + ".0", socket + ".-1", socket + ".01", socket + ".+1", socket + ".1x", socket + ".", socket + ".2147483648", socket + ".99999999999999999999",
		filepath.Join(directory, "missing"), filepath.Join(directory, "missing") + ".1", "unix:" + filepath.Join(directory, "missing.1"),
		socket + "/child", socket + "/child.1", "/" + strings.Repeat("a", 4096), "unix:" + strings.Repeat("b", 4096),
	} {
		t.Run("reject "+input, func(t *testing.T) {
			if got, err := parseX11Display(input); err == nil {
				t.Fatalf("xcb_parse_display rejects %q, PiG accepted %+v", input, got)
			}
		})
	}
}
