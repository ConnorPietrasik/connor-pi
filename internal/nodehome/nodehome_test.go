package nodehome

import (
	"errors"
	"os/user"
	"testing"
)

func TestDirIsNodesOSHomedir(t *testing.T) {
	entry := func() (*user.User, error) { return &user.User{HomeDir: "/home/entry"}, nil }
	none := func() (*user.User, error) { return nil, errors.New("user: unknown userid 1000") }
	env := func(values map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
	}
	for _, c := range []struct {
		name    string
		env     map[string]string
		current func() (*user.User, error)
		want    string
		wantErr bool
	}{
		{"HOME set", map[string]string{"HOME": "/h"}, entry, "/h", false},
		{"HOME set, no entry", map[string]string{"HOME": "/h"}, none, "/h", false},
		{"HOME empty is returned as it is", map[string]string{"HOME": ""}, entry, "", false},
		{"HOME empty, no entry", map[string]string{"HOME": ""}, none, "", false},
		{"HOME absent, the entry's home", nil, entry, "/home/entry", false},
		{"HOME absent, no entry throws", nil, none, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := dir(env(c.env), c.current)
			var thrown *Error
			if c.wantErr != errors.As(err, &thrown) || (err == nil) == c.wantErr {
				t.Fatalf("dir = %q, %v; want error %v", got, err, c.wantErr)
			}
			if got != c.want {
				t.Fatalf("dir = %q, want %q", got, c.want)
			}
		})
	}
}

func TestErrorIsNodesMessage(t *testing.T) {
	const want = "A system error occurred: uv_os_homedir returned ENOENT (no such file or directory)"
	if got := (&Error{}).Error(); got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
}
