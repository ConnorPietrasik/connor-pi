package ai

// pi: packages/ai/src/auth/oauth/openai-codex.ts

import (
	"net/http"
	"testing"

	stdjson "encoding/json"
)

// openai-codex.ts:127-146 rejects a token response unless access_token and refresh_token are truthy and expires_in has typeof "number", and reports JSON.stringify(json) of the parsed body: a string expires_in, null, an array and a scalar are "missing fields", the message is the compact re-serialization, and an overflowing literal parses to Infinity, which passes the type check and is stored as null.
func TestCodexTokenResponseMatchesPi(t *testing.T) {
	for _, tc := range []struct {
		body    string
		err     string
		expires string
	}{
		{body: `{"access_token":"a","refresh_token":"r","expires_in":"3600"}`, err: `{"access_token":"a","refresh_token":"r","expires_in":"3600"}`},
		{body: "{ \"access_token\" : \"a\",\n \"refresh_token\": \"\", \"expires_in\": 1.0 }", err: `{"access_token":"a","refresh_token":"","expires_in":1}`},
		{body: `null`, err: `null`},
		{body: `[]`, err: `[]`},
		{body: `0`, err: `0`},
		{body: `"tok"`, err: `"tok"`},
		{body: `true`, err: `true`},
		{body: `{"access_token":"a","refresh_token":"r"}`, err: `{"access_token":"a","refresh_token":"r"}`},
		{body: `{"access_token":"a","refresh_token":"r","expires_in":null}`, err: `{"access_token":"a","refresh_token":"r","expires_in":null}`},
		{body: `{"access_token":"a","refresh_token":"r","expires_in":1e999}`, expires: "null"},
	} {
		withMockCodexClient(t, func(*http.Request) (*http.Response, error) {
			return codexJSONResp(200, tc.body), nil
		})
		for _, operation := range []string{"refresh", "exchange"} {
			var creds OAuthCredentials
			var err error
			if operation == "refresh" {
				creds, err = RefreshCodexToken(t.Context(), "r")
			} else {
				creds, err = exchangeCodexAuthorizationCode(t.Context(), "code", "verifier", "http://localhost/cb")
			}
			if tc.err != "" {
				if want := "OpenAI Codex token " + operation + " response missing fields: " + tc.err; err == nil || err.Error() != want {
					t.Errorf("%s %q: error %v, want %q", operation, tc.body, err, want)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s %q: %v", operation, tc.body, err)
				continue
			}
			encoded, _ := stdjson.Marshal(creds)
			var object map[string]stdjson.RawMessage
			_ = stdjson.Unmarshal(encoded, &object)
			if got := string(object["expires"]); got != tc.expires {
				t.Errorf("%s %q: expires %s, want %s", operation, tc.body, got, tc.expires)
			}
		}
	}
}
