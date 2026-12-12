package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

type oauthPageCase struct {
	Message string `json:"message"`
	Details string `json:"details"`
}

// oauthPageCorpus is the fixed cases of the upstream comparison and 300 seeded strings built from the characters escapeHtml rewrites, already-escaped
// entities, newlines, tabs, non-ASCII text, astral characters and long runs, each used as the message and as the details.
func oauthPageCorpus() []oauthPageCase {
	cases := []oauthPageCase{
		{Message: "Signed in to Anthropic. You may now close this page."},
		{Message: "Anthropic authorization failed.", Details: `<script>alert(1)</script>"'&`},
		{Message: `bad <tag> & "quote" 'apos'`, Details: "line1\nline2 & more"},
		{Message: "State mismatch."},
		{Message: "already escaped &#34; &quot; &#39;", Details: "&amp;#34;"},
		{Message: ""},
		{Message: "", Details: "0"},
	}
	rng := rand.New(rand.NewSource(20261012))
	pieces := []string{"&", "<", ">", `"`, "'", "&amp;", "&lt;", "&#39;", "&#34;", "&quot;", "\n", "\r\n", "\t", " ", "text", "日本語", "😀", "e\u0301", "\u2028", "${x}", "`", "\\", "</div>", "<script>", strings.Repeat("a", 200), "\x00", "\u00a0"}
	random := func() string {
		var b strings.Builder
		for range rng.Intn(9) {
			b.WriteString(pieces[rng.Intn(len(pieces))])
		}
		return b.String()
	}
	for range 300 {
		cases = append(cases, oauthPageCase{Message: random(), Details: random()})
	}
	return cases
}

// TestOAuthPageCorpusDump prints the corpus for the Pi side of the oauth/32 parity scenario.
func TestOAuthPageCorpusDump(t *testing.T) {
	line, err := json.Marshal(oauthPageCorpus())
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("oauth-page-probes:%s\n", line)
}

// TestOAuthPageCorpusParity prints PiG's pages, one JSON line per page, for the oauth/32 parity scenario.
func TestOAuthPageCorpusParity(t *testing.T) {
	for _, c := range oauthPageCorpus() {
		for _, page := range []string{OAuthSuccessHTML(c.Message), OAuthErrorHTML(c.Message, c.Details)} {
			fmt.Printf("oauth-page-observation:%s\n", jsonLine(page))
		}
	}
}

// jsonLine is value as one JSON line the way JSON.stringify writes it, except that U+2028 and U+2029 stay escaped (the Pi script escapes them too).
func jsonLine(value string) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(out.String(), "\n")
}
