package pilock

import (
	"errors"
	"testing"
)

// epermMkdirError is the platform mkdir error Node reports as EPERM: on Windows, ERROR_ACCESS_DENIED, which mkdir returns while another process's release of the lock directory is still pending deletion.
func epermMkdirError(t *testing.T) error {
	t.Helper()
	for name, message := range nonEEXISTMkdirMessages {
		if message == "EPERM: operation not permitted" {
			return nonEEXISTMkdirErrors[name]
		}
	}
	t.Fatal("no mkdir error maps to EPERM")
	return nil
}

// reportAcquisition is the outcome both implementations are compared on: acquired, ELOCKED, or the message of any other error.
func reportAcquisition(err error) string {
	switch {
	case err == nil:
		return "acquired"
	case errors.Is(err, ErrLocked):
		return "code=ELOCKED"
	default:
		return "message=" + err.Error()
	}
}
