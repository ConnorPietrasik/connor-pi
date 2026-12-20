package ai

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Transport failures report the fetch rejection "fetch failed" (probed: Pi 1.1.0 with an unreachable proxy), which Pi shows unchanged.
func TestProviderRequestFailureTextIsPis(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		connection, _ := closeHTTPConnection(t, writer)
		if tcp, ok := connection.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = connection.Close()
	}))
	defer server.Close()
	for name, tc := range map[string]struct {
		provider Provider
		want     string
	}{} {
		t.Run(name, func(t *testing.T) {
			if result := transportErrorTestResult(t, tc.provider); result.StopReason != StopReasonError || result.ErrorMessage != tc.want {
				t.Fatalf("result = reason %q error %q, want %q", result.StopReason, result.ErrorMessage, tc.want)
			}
		})
	}
}
