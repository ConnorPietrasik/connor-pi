package minimatch

// Ports of the minimatch 11.0.3 tests that its commit range v10.2.6..v11.0.3 added or changed and that run on the options PiG ports (nocase, dot, nonegate): test/end-check.ts, test/merge-rows.ts, test/match-rows.ts (optimization level 1), test/multiple-non-adjacent-globstars.ts, test/split-cache.ts, test/cache.ts, test/escaping.js, test/patterns.js, test/tricky-negations.js, test/nocase-magic.js and test/the-sky-is-full-of-stars-at-least-100.ts. The inputs and expected results are the upstream ones; a row that sets an option PiG does not port (matchBase, partial, flipNegate, preserveMultipleSlashes, optimizationLevel 2, windowsPathsNoEscape, noext, braceExpandMax, maxGlobstarRecursion) is not ported. Rows are regenerated from the upstream files with the same inputs.

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// upstreamRow is [f, p, match, options] of the upstream tables.
type upstreamRow struct {
	f, p        string
	want        bool
	nocase, dot bool
	platform    string
}

var endCheckRows = []upstreamRow{
	{"a/b/", "a/*", true, false, false, "posix"},
	{"a/b/", "a/**/*", true, false, false, "posix"},
	{"a/b/", "a/b/*", false, false, false, "posix"},
	{"a/b//", "a/*", true, false, false, "posix"},
	{"a/b/", "*/b/", true, false, false, "posix"},
	{"a/b", "*/b/", false, false, false, "posix"},
	{"a/c/", "{**/b,c}", false, false, false, "posix"},
	{"a/c/", "{**/c,b}", true, false, false, "posix"},
	{"", "", true, false, false, "posix"},
	{"", "*", false, false, false, "posix"},
	{"/", "/", true, false, false, "posix"},
	{"//", "/", true, false, false, "posix"},
	{"/", "*", false, false, false, "posix"},
	{"a/b/c", "a/**", true, false, false, "posix"},
	{"x/b/c", "a/**", false, false, false, "posix"},
	{"a.md", "!*.js", true, false, false, "posix"},
	{"a.js", "!*.js", false, false, false, "posix"},
	{"src/a.js", "src/**", true, false, false, "posix"},
	{"xsrc/a.js", "src/**", false, false, false, "posix"},
	{"a/srcx/b", "**/src/**", false, false, false, "posix"},
	{"a/src/b", "**/src/**", true, false, false, "posix"},
	{"a/.git/x", "**/.git/**", true, false, true, "posix"},
	{"a/git/x", "**/.git/**", false, false, true, "posix"},
	{"a/test/b/c.js", "**/test/**/*.js", true, false, false, "posix"},
	{"a/tests/b/c.js", "**/test/**/*.js", false, false, false, "posix"},
	{"b/x/c", "{a,b}/x/*", true, false, false, "posix"},
	{"c/x/c", "{a,b}/x/*", false, false, false, "posix"},
	{"lib/a.js", "!src/**", true, false, false, "posix"},
	{"src/a.js", "!src/**", false, false, false, "posix"},
	{"src/a", "SRC/**", true, true, false, "posix"},
	{"a/b/c.js", "**/*.js", true, false, false, "posix"},
	{"c.js", "**/*.js", true, false, false, "posix"},
	{"/a/c.js", "**/*.js", true, false, false, "posix"},
	{"a/.b/c.js", "**/*.js", false, false, false, "posix"},
	{"a/.b/c.js", "**/*.js", true, false, true, "posix"},
	{".a/c.js", "**/*.js", false, false, false, "posix"},
	{"a/./c.js", "**/*.js", false, false, true, "posix"},
	{"a/../c.js", "**/*.js", false, false, true, "posix"},
	{"../c.js", "**/*.js", false, false, true, "posix"},
	{"a/..b/c.js", "**/*.js", true, false, true, "posix"},
	{"a/.../c.js", "**/*.js", true, false, true, "posix"},
	{"a//b//c.js", "**/*.js", true, false, false, "posix"},
	{"a/c.js/", "**/*.js", true, false, false, "posix"},
	{"a/.b/c.js/", "**/*.js", false, false, false, "posix"},
	{".c.js", "**/*.js", false, false, false, "posix"},
	{".c.js", "**/*.js", true, false, true, "posix"},
	{"a/.c.js", "**/.*", true, false, false, "posix"},
	{"a/b/c", "**/c", true, false, false, "posix"},
	{"a/.b/c", "**/c", false, false, false, "posix"},
	{"a/b/c/", "**/c", true, false, false, "posix"},
	{"a/b/c.js", "!**/*.js", false, false, false, "posix"},
	{"a/.b/c.js", "!**/*.js", true, false, false, "posix"},
	{"a/b/c.js", "{**/*.js,x}", true, false, false, "posix"},
	{"a/.b/c.js", "{**/*.js,*/.b/*}", true, false, false, "posix"},
	{"node_modules/x", "**/node_modules/**", true, false, false, "posix"},
	{"a/node_modules/x", "**/node_modules/**", true, false, false, "posix"},
	{"a/b/node_modules/x/y", "**/node_modules/**", true, false, false, "posix"},
	{"a/node_modules", "**/node_modules/**", false, false, false, "posix"},
	{"a/node_modules/", "**/node_modules/**", true, false, false, "posix"},
	{"a/node_modulesx/y", "**/node_modules/**", false, false, false, "posix"},
	{"a/.b/node_modules/x", "**/node_modules/**", false, false, false, "posix"},
	{"a/.b/node_modules/x", "**/node_modules/**", true, false, true, "posix"},
	{"a/node_modules/.x", "**/node_modules/**", false, false, false, "posix"},
	{"a/node_modules/.x", "**/node_modules/**", true, false, true, "posix"},
	{"a/node_modules/x/..", "**/node_modules/**", false, false, true, "posix"},
	{"/a/node_modules/x", "**/node_modules/**", true, false, false, "posix"},
	{"a//node_modules//x", "**/node_modules/**", true, false, false, "posix"},
	{"a/.git/x", "**/.git/**", true, false, false, "posix"},
	{"a/.git/x", "**/.git/**", true, false, true, "posix"},
	{".git/x", "**/.git/**", true, false, true, "posix"},
	{"a/dist/x", "**/@(dist|build)/**", true, false, false, "posix"},
	{"a/build", "**/@(dist|build)/**", false, false, false, "posix"},
	{"a/x/build/y", "**/@(dist|build)/**", true, false, false, "posix"},
	{"a/distx/y", "**/@(dist|build)/**", false, false, false, "posix"},
	{"src/a", "src/**", true, false, false, "posix"},
	{"src/a/b", "src/**", true, false, false, "posix"},
	{"src", "src/**", false, false, false, "posix"},
	{"src/", "src/**", true, false, false, "posix"},
	{"a/src/b", "src/**", false, false, false, "posix"},
	{"src/.a", "src/**", false, false, false, "posix"},
	{"src/.a", "src/**", true, false, true, "posix"},
	{"src/a/..", "src/**", false, false, true, "posix"},
	{"lib/a", "@(src|lib)/**", true, false, false, "posix"},
	{"test/a", "@(src|lib)/**", false, false, false, "posix"},
	{"a/node_modules/x", "!**/node_modules/**", false, false, false, "posix"},
	{"a/lib/x", "!**/node_modules/**", true, false, false, "posix"},
	{"a/b/x.js", "{**/b/**,c}", true, false, false, "posix"},
}

// test/end-check.ts: each case is matched twice, as the upstream loop does, and must equal the full match.
func TestUpstreamEndCheck(t *testing.T) {
	for _, r := range endCheckRows {
		for range 2 {
			if got := Match(r.f, r.p, Options{NoCase: r.nocase, Dot: r.dot}); got != r.want {
				t.Errorf("Match(%q, %q, nocase=%v dot=%v platform=%q) = %v, want %v", r.f, r.p, r.nocase, r.dot, r.platform, got, r.want)
			}
		}
	}
}

func portionKinds(row []portion) []string {
	out := make([]string, len(row))
	for i, p := range row {
		switch {
		case p.globstar:
			out[i] = "**"
		case p.m != nil:
			out[i] = "matcher:" + p.m.pattern
		default:
			out[i] = p.s
		}
	}
	return out
}

// test/merge-rows.ts: rows of brace expansion that differ in one matcher portion become one row with @(...).
func TestUpstreamMergeRows(t *testing.T) {
	cases := []struct {
		p     string
		parts [][]string
	}{
		{"**/*.{js,ts}", [][]string{{"**", "@(*.js|*.ts)"}}},
		{"{a,b}*/{c,d}*", [][]string{{"@(a*|b*)", "@(c*|d*)"}}},
		{"x/{*.a,*.b}/{*.c,d}", [][]string{{"x", "@(*.a|*.b)", "*.c"}, {"x", "@(*.a|*.b)", "d"}}},
		// strings stay strings, so they have no magic
		{"{a,b}/x", [][]string{{"a", "x"}, {"b", "x"}}},
		// portions that would change meaning in @(...)
		{"{x|,y}*", [][]string{{"x|*"}, {"y*"}}},
		{"{@(a,b*}", [][]string{{"@(a"}, {"b*"}}},
		{"{*(a)b),c*}", [][]string{{"*(a)b)"}, {"c*"}}},
		{"{?(),*a}", [][]string{{"?()"}, {"*a"}}},
		{"{[[:alpha:]],*a}", [][]string{{"[[:alpha:]]"}, {"*a"}}},
		{"{a,b}*\\", [][]string{{"a*\\"}, {"b*\\"}}},
	}
	for _, c := range cases {
		m, _ := New(c.p, Options{})
		if !reflect.DeepEqual(m.globParts, c.parts) {
			t.Errorf("%q: globParts = %q, want %q", c.p, m.globParts, c.parts)
		}
	}
	m, _ := New("{a,b}*/{c,d}*", Options{})
	if len(m.set) != len(m.globParts) || !slices.Equal(portionKinds(m.set[0]), []string{"matcher:@(a*|b*)", "matcher:@(c*|d*)"}) {
		t.Errorf("set = %v for globParts %q", m.set, m.globParts)
	}
	re := regexp.MustCompile(`^(.*/)?[^.][^/]*\.[jt]s$`)
	for _, f := range []string{"x.js", "a/x.ts", "a/x.md", ".x.js", "a/.x.ts"} {
		if got := Match(f, "**/*.{js,ts}", Options{}); got != re.MatchString(f) {
			t.Errorf("Match(%q) = %v, want %v", f, got, re.MatchString(f))
		}
	}
	if !Match(".x.js", "**/*.{js,ts}", Options{Dot: true}) {
		t.Error("dot: .x.js does not match")
	}
}

// test/match-rows.ts: a row of the set is matched against the split path.
func TestUpstreamMatchRows(t *testing.T) {
	for _, r := range []upstreamRow{
		{"a/b/c", "a/*/c", true, false, false, ""},
		{"a/b/d", "a/*/c", false, false, false, ""},
		{"a/b", "a/*/c", false, false, false, ""},
		{"a/x/y/c.js", "a/**/c.js", true, false, false, ""},
		{"a/.x/c.js", "a/**/c.js", false, false, false, ""},
	} {
		if got := Match(r.f, r.p, Options{}); got != r.want {
			t.Errorf("Match(%q, %q) = %v, want %v", r.f, r.p, got, r.want)
		}
	}
}

// test/multiple-non-adjacent-globstars.ts, without the options PiG does not port: the globstar walks stay fast, and a body section is tried once per place.
func TestUpstreamNonAdjacentGlobstars(t *testing.T) {
	fast := func(name string, f func()) {
		start := time.Now()
		f()
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s took %v, want under 1s", name, d)
		}
	}
	pattern := strings.Repeat("**/a/", 50) + "b/**"
	patha := strings.Repeat("a/", 100) + "a"
	pathb := strings.Repeat("a/", 100) + "b/c/d/.e/a/b"
	fast("GHSA-7r86-cg39-jmmj", func() {
		if Match(patha, pattern, Options{}) || !Match(pathb, pattern, Options{Dot: true}) || Match(pathb, pattern, Options{}) {
			t.Error("GHSA-7r86-cg39-jmmj: wrong result")
		}
	})
	alphabet := strings.Repeat("abcdefghijklmnopqrstuvwxyz", 5)
	letters := strings.Split(alphabet, "")
	exclude := func(c string) []string {
		return slices.DeleteFunc(slices.Clone(letters), func(x string) bool { return x == c })
	}
	var all []string
	for _, c := range letters {
		all = append(all, exclude(c)...)
	}
	path := strings.Join(all, "/") + "/" + strings.Join(append(exclude("a"), "a"), "/")
	fast("alphabetical", func() {
		if !Match(path, "**/"+strings.Join(letters, "/**/")+"/**", Options{}) {
			t.Error("alphabetical: want a match")
		}
	})
	for _, r := range []upstreamRow{
		{".x/.y/.z/", ".x/**/*/*/**", true, false, true, ""},
		{".x/.y/.z", ".x/**/*/*/**", false, false, true, ""},
		{".x/.y/.z/", ".x/**/**/*", true, false, true, ""},
		{".x/", ".x/**/**/*", false, false, true, ""},
		// body sections that differ in length (minimatch#329) at level 1
		{"a/b/c/d/e", "**/a/b/c/**/d/**", true, false, false, ""},
		{"x/a/b/c/d/e", "**/a/b/c/**/d/**", true, false, false, ""},
		{"a/b/c/x/d/e", "**/a/b/c/**/d/**", true, false, false, ""},
		{"a/b/c/e", "**/a/b/c/**/d/**", false, false, false, ""},
		{"a/b/c/d", "**/a/b/c/**/d/**", false, false, false, ""},
		{"a/b/c/d/e", "**/d/**/a/b/c/**", false, false, false, ""},
		{"d/x/a/b/c/e", "**/d/**/a/b/c/**", true, false, false, ""},
		// the tail is not walked by the last **
		{".x/.x", "**/.x/**/.x", true, false, false, ""},
		{"a/.x/b/.x", "**/.x/**/.x", true, false, false, ""},
		{"a/.x/.y/.x", "**/.x/**/.x", false, false, false, ""},
	} {
		if got := Match(r.f, r.p, Options{Dot: r.dot}); got != r.want {
			t.Errorf("Match(%q, %q, dot=%v) = %v, want %v", r.f, r.p, r.dot, got, r.want)
		}
	}
}

// test/escaping.js "escapes in *.ext are not compared literally", test/cache.ts, test/the-sky-is-full-of-stars-at-least-100.ts and test/tricky-negations.js.
func TestUpstreamChangedCases(t *testing.T) {
	for _, r := range []upstreamRow{
		{"a.js", `*.j\s`, true, false, false, ""},
		{`a.j\s`, `*.j\s`, false, false, false, ""},
		{"a.JS", `*.j\s`, true, true, false, ""},
		{".x", "*", false, false, false, ""},
		{".x", "*", true, false, true, ""},
		{"X", "x", true, true, false, ""},
		{"X", "x", false, false, false, ""},
		{"foojs.js", "*(*.json|!(*.js))", true, false, false, ""},
		{"foojs.js", "+(*.json|!(*.js))", true, false, false, ""},
		{"foojs.js", "@(*.json|!(*.js))", false, false, false, ""},
		{"foojs.js", "?(*.json|!(*.js))", false, false, false, ""},
	} {
		if got := Match(r.f, r.p, Options{NoCase: r.nocase, Dot: r.dot}); got != r.want {
			t.Errorf("Match(%q, %q, nocase=%v dot=%v) = %v, want %v", r.f, r.p, r.nocase, r.dot, got, r.want)
		}
	}
	me, _ := New("a/*/b", Options{})
	sky, _ := New("a/"+strings.Repeat("*", 100)+"/b", Options{})
	for _, f := range []string{"a/x/b", "a/.x/b", "a//b", "a/x/y/b", "a/x/c"} {
		if sky.Match(f) != me.Match(f) {
			t.Errorf("a hundred stars and one differ for %q", f)
		}
	}
	// test/nocase-magic.js: a portion with magic is a matcher with nocase, the rest strings.
	m, _ := New("../x*", Options{NoCase: true})
	if got := portionKinds(m.set[0]); !slices.Equal(got, []string{"..", "matcher:x*"}) {
		t.Errorf("set = %q", got)
	}
}

// test/patterns.js: the cases whose expected files changed in 11.0.3, with nonegate where upstream sets it.
func TestUpstreamChangedPatterns(t *testing.T) {
	list := func(files []string, pattern string, o Options) []string {
		var out []string
		for _, f := range files {
			if Match(f, pattern, o) {
				out = append(out, f)
			}
		}
		return out
	}
	// an unclosed extglob start is a literal; Bash 5 does not match this file
	files := []string{`+(a|b\|c\\|d\\|e\\\\|f\\\\|g`, "a", `b\c`}
	if got := list(files, `+(a|*\|c\\|d\\\|e\\\\|f\\\\\|g`, Options{}); len(got) != 0 {
		t.Errorf("unclosed +( matched %q, want none", got)
	}
	// an unclosed *( is a literal *(, as in Bash 5
	braced := []string{"a", "(b|c", "*(b|c", "d)"}
	if got := list(braced, "{a,*(b|c,d)}", Options{}); !slices.Equal(got, []string{"a", "*(b|c", "d)"}) {
		t.Errorf("{a,*(b|c,d)} matched %q", got)
	}
	// !(.a|js) can match the empty string, then @(.*) matches the dotfile
	dots := []string{".a", ".a.js", ".js", "a.js"}
	if got := list(dots, "!(.a|js)@(.*)", Options{NoNegate: true}); !slices.Equal(got, dots) {
		t.Errorf("!(.a|js)@(.*) matched %q, want all of %q", got, dots)
	}
}
