package pilock

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/nodeerrno"
)

// recordLockWaits replaces Math.random with 0, as the Pi tests do, and records every wait of the retry loops instead of sleeping.
func recordLockWaits(t *testing.T) *[]time.Duration {
	t.Helper()
	previousRandom, previousSync, previousAsync := lockRandom, syncSleep, asyncSleep
	waits := &[]time.Duration{}
	lockRandom = func() float64 { return 0 }
	syncSleep = func(d time.Duration) { *waits = append(*waits, d) }
	asyncSleep = func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
	t.Cleanup(func() { lockRandom, syncSleep, asyncSleep = previousRandom, previousSync, previousAsync })
	return waits
}

// writeAuthJSON is the Pi test's writeAuthJson({}).
func writeAuthJSON(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	createLockTarget(t, path)
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// packages/coding-agent/test/auth-storage.test.ts "Windows EPERM on lock acquisition" covered a delete-pending lock directory, which only Windows makes: FileAuthStorageBackend retried EPERM there. A Linux mkdir does not report EPERM for a removed directory, so an attempt that fails with anything but ELOCKED ends the loop at once.
func TestAuthLockDoesNotRetryAnErrorThatIsNotContention(t *testing.T) {
	path := writeAuthJSON(t)
	recordLockWaits(t)
	calls := stubMkdir(t, func(call int, real func() error) error {
		if call == 1 {
			return &fs.PathError{Op: "mkdir", Path: path + ".lock", Err: syscall.EPERM}
		}
		return real()
	})
	lock, err := Acquire(t.Context(), path)
	if lock != nil {
		_ = lock.Release()
		t.Fatal("acquired, want the EPERM rejection")
	}
	if code := nodeerrno.ErrorCode(err); code != "EPERM" {
		t.Fatalf("err = %v (code %q), want code EPERM", err, code)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("lock attempts = %d, want 1", got)
	}
}

// Pi 1.2.0 changed only auth-storage.ts: settings-manager.ts acquireLockSyncWithRetry (lines 195-215) and trust-manager.ts acquireTrustLockSync (lines 137-164) still throw every code but ELOCKED, so AcquireSync surfaces the first failure after one attempt.
func TestSettingsLockThrowsEveryCodeButContention(t *testing.T) {
	path := writeAuthJSON(t)
	waits := recordLockWaits(t)
	calls := stubMkdir(t, func(int, func() error) error {
		return &fs.PathError{Op: "mkdir", Path: path + ".lock", Err: syscall.EPERM}
	})
	lock, err := AcquireSync(path)
	if lock != nil {
		_ = lock.Release()
		t.Fatal("acquired, want the EPERM rejection")
	}
	if code := nodeerrno.ErrorCode(err); code != "EPERM" {
		t.Fatalf("err = %v (code %q), want code EPERM", err, code)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("lock attempts = %d, want 1", got)
	}
	if len(*waits) != 0 {
		t.Fatalf("waits = %v, want none", *waits)
	}
	if _, ok := errors.AsType[*fs.PathError](err); !ok {
		t.Fatalf("err = %v, want the mkdir failure itself", err)
	}
}
