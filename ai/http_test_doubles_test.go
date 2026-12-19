package ai

// Generic HTTP test doubles shared by the ai package's tests. They outlived the provider their names came from, so
// they live in a file of their own rather than in one provider's test file.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

type metaRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip metaRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func metaJSONResponse(status int, body any) *http.Response {
	encoded, _ := json.Marshal(body)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(string(encoded))),
	}
}
func errorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}
