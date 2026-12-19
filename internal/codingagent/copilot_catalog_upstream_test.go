package codingagent

import (
	"net/http"
)

type copilotCatalogTransport func(*http.Request) (*http.Response, error)

func (f copilotCatalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
