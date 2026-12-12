// SPDX-License-Identifier: MIT

package coding

import "net/http"

// compatTransport is an http.RoundTripper of a function, so a test can watch the request a provider builds.
type compatTransport func(*http.Request) (*http.Response, error)

func (f compatTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
