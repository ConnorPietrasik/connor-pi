// SPDX-License-Identifier: MIT

package oauth_test

import (
	"github.com/Pi-in-Go/PiG/internal/nodeurl"
	"github.com/Pi-in-Go/PiG/mcp/oauth"
	"net/url"
	"testing"
)

func searchParams(u oauth.URL) url.Values { return nodeurl.SearchParams(u.Query) }

func mustURL(t *testing.T, text string) oauth.URL {
	t.Helper()
	u, err := nodeurl.ParseURL(text)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
