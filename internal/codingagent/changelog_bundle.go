//go:build !pig_strip_changelog

package codingagent

import (
	"io"
	"strings"
)

// This build bundles no changelog: the root package's CHANGELOG.md embed is gone, so /changelog lists nothing and
// the startup What's New never fires. bundledChangelogText is the seam tests replace to drive the parser and the
// update notice.
var bundledChangelogText = func() string { return "" }

// bundledChangelog is the changelog text behind /changelog and the startup What's New.
func bundledChangelog() string { return bundledChangelogText() }

// bundledChangelogReader streams the same text for the startup What's New, which reads only the entries newer than
// the recorded version (parseChangelogNewerThan).
func bundledChangelogReader() io.Reader { return strings.NewReader(bundledChangelogText()) }
