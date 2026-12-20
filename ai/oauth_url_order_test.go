package ai

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var anthropicLoopbackPort = regexp.MustCompile(`localhost%3A[0-9]+%2Fcallback`)

// queryKeys lists the keys of a raw query in the order they appear.
func queryKeys(t *testing.T, rawURL string) []string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for pair := range strings.SplitSeq(parsed.RawQuery, "&") {
		key, _, _ := strings.Cut(pair, "=")
		keys = append(keys, key)
	}
	return keys
}

// placeholderQuery replaces the generated values of the named query keys with
// fixed placeholders so the rest of the URL can be compared byte for byte.
func placeholderQuery(t *testing.T, rawURL string, placeholders map[string]string) string {
	t.Helper()
	base, rawQuery, ok := strings.Cut(rawURL, "?")
	if !ok {
		t.Fatalf("URL has no query: %s", rawURL)
	}
	pairs := strings.Split(rawQuery, "&")
	for i, pair := range pairs {
		key, _, _ := strings.Cut(pair, "=")
		if placeholder, ok := placeholders[key]; ok {
			pairs[i] = key + "=" + placeholder
		}
	}
	return base + "?" + strings.Join(pairs, "&")
}

func TestOrderedQueryMatchesURLSearchParamsSerializer(t *testing.T) {
	cases := []struct {
		pairs []string
		want  string
	}{
		{[]string{"b", "1", "a", "2"}, "b=1&a=2"},
		{[]string{"a", "~*-._ !'()/:é"}, "a=%7E*-._+%21%27%28%29%2F%3A%C3%A9"},
		{[]string{"k y", "a&b=c+d%"}, "k+y=a%26b%3Dc%2Bd%25"},
		{[]string{"empty", ""}, "empty="},
		{nil, ""},
	}
	for _, tc := range cases {
		if got := orderedQuery(tc.pairs...); got != tc.want {
			t.Errorf("orderedQuery(%q) = %q, want %q", tc.pairs, got, tc.want)
		}
	}
}

// orderedQuery is URLSearchParams.toString for a flat name, value, name, value list.
func orderedQuery(pairs ...string) string {
	fields := make(formFields, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		fields = append(fields, [2]string{pairs[i], pairs[i+1]})
	}
	return fields.Encode()
}
