package subprocess

import (
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestSocketRuntimeBaseKeepsADirectoryWhoseSocketsFit(t *testing.T) {
	for _, dir := range []string{
		"/run/user/1000/pig",
		"/" + strings.Repeat("d", unixSocketPathLimit-worstRuntimeSocketSuffix-1),
	} {
		if got := socketRuntimeBase(dir, 501); got != dir {
			t.Errorf("socketRuntimeBase(%q) = %q, want the directory kept", dir, got)
		}
	}
}

// A socket directory two bytes deeper than the directory the e-<counter>.sock leaf (24 bytes with its <prefix><uint32> directory) kept is kept now that the longest leaf is 9 bytes (22 below the directory), and a directory one byte deeper than that falls back: so the branch changes only for a directory whose length is the limit less 23 or less 22, and neither a default Linux directory (/run/user/<uid>/pig, about 20 bytes) is near them.
func TestSocketRuntimeBaseBranchAtTheEdgeOfTheShorterLeaf(t *testing.T) {
	if worstRuntimeSocketSuffix != 22 {
		t.Fatalf("worstRuntimeSocketSuffix = %d, the rows below name the lengths for 22", worstRuntimeSocketSuffix)
	}
	for _, test := range []struct {
		length int
		kept   bool
	}{
		{unixSocketPathLimit - 24, true}, // kept before and now
		{unixSocketPathLimit - 23, true}, // fell back before the shorter leaf
		{unixSocketPathLimit - 22, true}, // fell back before the shorter leaf
		{unixSocketPathLimit - 21, false},
		{unixSocketPathLimit - 20, false},
	} {
		dir := "/" + strings.Repeat("d", test.length-1)
		got := socketRuntimeBase(dir, 501)
		if kept := got == dir; kept != test.kept || (!kept && got != "/tmp/pig-501") {
			t.Errorf("socketRuntimeBase(a %d-byte directory (limit %d)) = %q, want kept = %v", test.length, unixSocketPathLimit, got, test.kept)
		}
		if test.kept {
			if err := validateUnixSocketPath(dir + "/" + socketRuntimeDirPrefix + "4294967295/" + worstRuntimeSocketLeaf); err != nil {
				t.Errorf("a kept %d-byte directory does not hold the longest socket path: %v", test.length, err)
			}
		}
	}
}

// oldWorstRuntimeSocketSuffix is what the socket directory budget was before the shorter leaf: os.MkdirTemp's h<uint32> directory and an e-<counter>.sock leaf of up to four digits (24 bytes).
const oldWorstRuntimeSocketSuffix = len("/h4294967295/e-9999.sock")

// A $TMPDIR makes the socket directory $TMPDIR/pig-<uid>, 15 bytes below it for the widest uid (ten digits). Whether the socket directory is kept is a length test against the limit less the worst suffix, so the shorter leaf moves the edge by two bytes and changes the branch of a $TMPDIR of two lengths only: with the limit at 107 and the edge 83 before and 85 now, 68 bytes is kept before and now, 69 and 70 bytes fell back to /tmp/pig-<uid> before and are kept now, and 71 bytes falls back both times. A $TMPDIR of any other length is on the branch it was on.
func TestATempDirOf69Or70BytesIsKeptNowAndFellBackBefore(t *testing.T) {
	if oldWorstRuntimeSocketSuffix != 24 || worstRuntimeSocketSuffix != 22 {
		t.Fatalf("the suffixes are %d before and %d now, the rows name the lengths for 24 and 22", oldWorstRuntimeSocketSuffix, worstRuntimeSocketSuffix)
	}
	const widestUID = math.MaxInt32 // ten digits, as the widest uid is
	for _, test := range []struct {
		tmpLen     int
		keptBefore bool
		keptNow    bool
		socketLen  int
	}{
		{67, true, true, 82},
		{68, true, true, 83},
		{69, false, true, 84},
		{70, false, true, 85},
		{71, false, false, 86},
	} {
		tmp := "/" + strings.Repeat("t", test.tmpLen-1)
		dir := socketDirFrom("", tmp, "/unused", widestUID)
		if len(dir) != test.socketLen {
			t.Fatalf("a %d-byte $TMPDIR gives a %d-byte socket directory %q, want %d", test.tmpLen, len(dir), dir, test.socketLen)
		}
		if before := len(dir)+oldWorstRuntimeSocketSuffix <= unixSocketPathLimit; before != test.keptBefore {
			t.Errorf("a %d-byte $TMPDIR was kept before = %v, the row says %v", test.tmpLen, before, test.keptBefore)
		}
		got := socketRuntimeBase(dir, widestUID)
		if kept := got == dir; kept != test.keptNow || (!kept && got != fmt.Sprintf("/tmp/pig-%d", widestUID)) {
			t.Errorf("a %d-byte $TMPDIR gives the socket base %q for the directory %q, want kept = %v", test.tmpLen, got, dir, test.keptNow)
		}
	}
}

// The directories a default user gets are far from every edge, so they are on the branch they were on: Linux's is $XDG_RUNTIME_DIR/pig, or $TMPDIR/pig-<uid>.
func TestADefaultUsersSocketDirectoryIsKeptBeforeAndNow(t *testing.T) {
	for _, test := range []struct {
		xdg, tmp  string
		uid       int
		socketLen int
	}{
		{"/run/user/1000", "", 1000, 18},
		{"/run/user/2147483647", "", math.MaxInt32, 24},
		{"", "/tmp", 1000, 13},
	} {
		dir := socketDirFrom(test.xdg, test.tmp, "/tmp", test.uid)
		if len(dir) != test.socketLen {
			t.Fatalf("the default socket directory %q is %d bytes, want %d", dir, len(dir), test.socketLen)
		}
		if len(dir)+oldWorstRuntimeSocketSuffix > unixSocketPathLimit {
			t.Errorf("the default socket directory %q was not kept before", dir)
		}
		if got := socketRuntimeBase(dir, test.uid); got != dir {
			t.Errorf("the default socket directory %q is not kept now: %q", dir, got)
		}
	}
}

func TestSocketRuntimeBaseFallsBackWhenASocketPathCouldExceedTheLimit(t *testing.T) {
	dir := "/" + strings.Repeat("d", unixSocketPathLimit-worstRuntimeSocketSuffix)
	if got := socketRuntimeBase(dir, 501); got != "/tmp/pig-501" {
		t.Errorf("socketRuntimeBase(a %d-byte directory) = %q, want %q", len(dir), got, "/tmp/pig-501")
	}
}

// The runtime directory a Host creates is no longer than the one worstRuntimeSocketSuffix budgets for, so a base that
// socketRuntimeBase keeps holds every socket path the Host can produce.
func TestEnsureSockRuntimeDirNameFitsTheWorstCaseSuffix(t *testing.T) {
	host := &Host{socketDir: t.TempDir()}
	dir, err := host.ensureSockRuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sep := string(filepath.Separator)
	name := filepath.Base(dir)
	if !strings.HasPrefix(name, socketRuntimeDirPrefix) {
		t.Fatalf("runtime directory %q lacks the prefix %q", name, socketRuntimeDirPrefix)
	}
	if got := len(sep + name + sep + worstRuntimeSocketLeaf); got > worstRuntimeSocketSuffix {
		t.Fatalf("runtime directory %q gives a %d-byte socket suffix; worstRuntimeSocketSuffix is %d", name, got, worstRuntimeSocketSuffix)
	}
}

// A $TMPDIR deep enough that <socketDir>/h<N>/<count>.s exceeds the Unix socket limit still leaves a working Host: the
// extension process cannot start when its socket path is too long, and Pi's in-process extensions have no such limit.
func TestNewSocketPathUsesAShortDirectoryWhenTheSocketDirectoryIsDeep(t *testing.T) {
	deep := filepath.Join(t.TempDir(), strings.Repeat("d", unixSocketPathLimit))
	host := &Host{socketDir: deep}
	path, err := host.newSocketPath()
	if err != nil {
		t.Fatalf("newSocketPath under a %d-byte socket directory: %v", len(deep), err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(host.sockRuntimeDir) })
	if len(path) > unixSocketPathLimit {
		t.Fatalf("socket path has %d bytes: %q", len(path), path)
	}
	if strings.HasPrefix(path, deep) {
		t.Fatalf("socket path %q stayed under the deep directory", path)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen on %q: %v", path, err)
	}
	_ = listener.Close()
	info, err := os.Stat(filepath.Dir(path))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("runtime directory %q: %v, %v", filepath.Dir(path), info, err)
	}
}

// The fallback base /tmp/pig-<uid> sits in a shared directory: a base another user could write lets that user rename
// the Host's private runtime directory and substitute its own before the Host binds its sockets. A Host takes a base
// only when it is a real directory it owns, and makes an owned base private again.
func TestEnsureSockRuntimeDirRequiresAPrivateOwnedBase(t *testing.T) {
	// A short base under /tmp, so socketRuntimeBase keeps it rather than falling back.
	parent, err := os.MkdirTemp("/tmp", "pig-base-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(parent) })
	wide := filepath.Join(parent, "wide")
	if err := os.Mkdir(wide, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(wide, 0o777); err != nil {
		t.Fatal(err)
	}
	host := &Host{socketDir: wide}
	dir, err := host.ensureSockRuntimeDir()
	if err != nil {
		t.Fatalf("an owned base with wide permissions: %v", err)
	}
	if filepath.Dir(dir) != wide {
		t.Fatalf("runtime directory %q is not below the base %q", dir, wide)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if info, err := os.Stat(wide); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("base %q after use: %v, %v; want mode 0700", wide, info, err)
	}

	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(parent, "link")
	testenv.RequireDirectoryLink(t, target, link)
	linked := &Host{socketDir: link}
	if dir, err := linked.ensureSockRuntimeDir(); err == nil {
		_ = os.RemoveAll(dir)
		t.Fatalf("a symlinked base was accepted: runtime directory %q", dir)
	}
}
