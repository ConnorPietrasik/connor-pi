package outputfiles

// pi: packages/coding-agent/src/utils/output-files.ts

import (
	"path/filepath"
	"testing"
)

// output-files.ts:19 joins Node's os.tmpdir(). On Linux that is the first non-empty TMPDIR, TMP or TEMP, else /tmp (Node 24 lib/os.js tmpdir
// and src/node_os.cc GetTempDir). Go's os.TempDir reads only TMPDIR.
func TestOutputFilesUseNodeTmpdir(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", "")
	t.Setenv("TMP", first)
	t.Setenv("TEMP", second)
	path, err := WriteFile("pi-test", ".txt", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != first {
		t.Fatalf("output file %s, want it in %s", path, first)
	}
	stream := OpenStream("pi-test", ".txt")
	res := stream.Close()
	if !res.Saved() {
		t.Fatalf("Close() = %+v, want saved", res)
	}
	if filepath.Dir(res.Path) != first {
		t.Fatalf("stream file %s, want it in %s", res.Path, first)
	}
}

func TestNodeTmpdir(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"TMPDIR", map[string]string{"TMPDIR": "/a", "TMP": "/b", "TEMP": "/c"}, "/a"},
		{"empty TMPDIR falls through", map[string]string{"TMPDIR": "", "TMP": "/b", "TEMP": "/c"}, "/b"},
		{"TEMP", map[string]string{"TEMP": "/c/"}, "/c"},
		{"default", nil, "/tmp"},
		{"root keeps its slash", map[string]string{"TMPDIR": "/"}, "/"},
		{"strips one trailing slash", map[string]string{"TMPDIR": "/a//"}, "/a/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nodeTmpdir(func(name string) string { return tc.env[name] }); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
