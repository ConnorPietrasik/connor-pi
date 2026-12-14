// SPDX-License-Identifier: MIT

package main

// allowed records a reviewed false positive: path is the exact repository-relative file and code the rule it trips. An entry that no longer matches a hit fails the gate, so the list only shrinks. Private-term findings (FG006) are never allowlisted.
type allowed struct {
	path   string
	code   string
	reason string
}

var allowlist = []allowed{
	{
		path:   "tui/internal/hljs/testdata/corpus.json",
		code:   codeHomePath,
		reason: "highlight.js language sample corpus; the /home/kew string is a RenderMan RIB search-path sample in a public highlighter test input, not an account path.",
	},
	{
		path:   "internal/nodepath/testdata/resolve_cases.json",
		code:   codeHomePath,
		reason: "Oracle corpus for Node's path.win32.resolve; C:\\Users\\session. is a trailing-dot normalization case, not an account path.",
	},
}
