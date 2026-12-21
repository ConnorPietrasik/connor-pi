package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"syscall"
	"testing"
)

func TestReadOnlyConfigRootError(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"EROFS":               {&fs.PathError{Op: "mkdir", Path: "/x", Err: syscall.EROFS}, true},
		"EACCES":              {&fs.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}, true},
		"permission":          {fs.ErrPermission, true},
		"wrapped EROFS":       {fmt.Errorf("write Piglet verification cache: %w", &fs.PathError{Op: "rename", Path: "/x", Err: syscall.EROFS}), true},
		"not exist":           {&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}, false},
		"lock wait timed out": {context.DeadlineExceeded, false},
		"plain":               {errors.New("disk is full"), false},
		"nil":                 {nil, false},
	} {
		if got := isReadOnlyConfigRootError(tc.err); got != tc.want {
			t.Errorf("%s: isReadOnlyConfigRootError(%v) = %v, want %v", name, tc.err, got, tc.want)
		}
	}
}

// A read-only config root (a Nix or container image home, a locked-down CI cache) cannot hold the extension SDK stage. Pi has no
// Binary to verify; on the same root Pi warns about its own settings lock (the "Invalid settings file" line). PiG adds no warning
// of its own there (D157), and `pig diagnose` reports the read-only root.
