package ai

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Pi bounds each stored OAuth refresh with AbortSignal.any([signal, AbortSignal.timeout(15_000)]) (resolve.ts:149-153; 0.99.1 resolve.ts:132-135). The Copilot refresh runs while the manager holds the store's lock, so without that bound a hung refresh would hold the lock, and every other process waiting on it, indefinitely.
func TestCopilotTokenRefreshUnderTheLockIsBoundedUpstream(t *testing.T) {
	expired := time.Now().Add(-10 * time.Minute).UnixMilli()
	path := filepath.Join(t.TempDir(), "auth.json")
	stored := fmt.Sprintf(`{"github-copilot":{"type":"oauth","access":"old-access","refresh":"ghu_old","expires":%d}}`, expired)
	if err := os.WriteFile(path, []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	auth, err := NewAuthStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	type callerKey struct{}
	caller, cancel := context.WithCancel(context.WithValue(t.Context(), callerKey{}, "caller"))
	defer cancel()
	var deadline time.Time
	var bounded, derived bool
	previous := refreshCopilotCredential
	refreshCopilotCredential = func(ctx context.Context, _, _ string) (Credential, error) {
		deadline, bounded = ctx.Deadline()
		derived = ctx.Value(callerKey{}) == "caller"
		return Credential{Type: CredentialOAuth, Access: "refreshed", Refresh: "ghu_old", Expires: time.Now().Add(time.Hour).UnixMilli()}, nil
	}
	t.Cleanup(func() { refreshCopilotCredential = previous })
	start := time.Now()
	if token, err := (&copilotTokenManager{auth: auth}).getAccessToken(caller); err != nil || token != "refreshed" {
		t.Fatalf("getAccessToken = %q, %v", token, err)
	}
	if !bounded || deadline.After(start.Add(defaultOAuthRefreshTimeout+time.Second)) || deadline.Before(start.Add(defaultOAuthRefreshTimeout-time.Second)) {
		t.Fatalf("refresh deadline = %v (bounded %v), want about %v after the call", deadline.Sub(start), bounded, defaultOAuthRefreshTimeout)
	}
	if !derived {
		t.Fatal("the refresh context does not carry the caller's context")
	}
}
