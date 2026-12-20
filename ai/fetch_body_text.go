package ai

import (
	"bytes"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

var utf8BOM = []byte("\xef\xbb\xbf")

// fetchBodyText is the text a Node fetch Response's text() and json() read:
// UTF-8 decoded with one U+FFFD for each maximal ill-formed subpart (WHATWG
// "UTF-8 decode"), not one per byte or per run, after up to two leading byte
// order marks are dropped.
func fetchBodyText(raw []byte) string {
	return jsstring.FromUTF8(bytes.TrimPrefix(bytes.TrimPrefix(raw, utf8BOM), utf8BOM))
}