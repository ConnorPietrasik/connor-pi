package ai

// Generic HTTP test doubles shared by the ai package's tests. They outlived the provider their names came from, so
// they live in a file of their own rather than in one provider's test file.

import (
	"net/http"
)

type metaRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip metaRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func errorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}
