// © 2016 and later: Unicode, Inc. and others.
// Copyright (C) 1999-2016, International Business Machines Corporation and others.
// ICU word.txt rule tailoring translation; see LICENSES/Unicode-3.0.txt.

package wordsegmenter

// Ports packages/tui/src/utils.ts

import (
	"iter"
	"sort"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/words"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

// SegmentData mirrors the word-granularity fields of Intl.SegmentData. Index counts UTF-16 units.
type SegmentData struct {
	Segment    string
	Index      int
	Input      string
	IsWordLike bool
}

func wordLike(text string) bool {
	for _, r := range text {
		if r < 128 {
			if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
				return true
			}
			continue
		}
		i := sort.Search(len(wordLikeRanges), func(i int) bool { return wordLikeRanges[i][1] >= r })
		if i < len(wordLikeRanges) && wordLikeRanges[i][0] <= r {
			return true
		}
	}
	return false
}

// Segments applies Unicode word rules with ICU word.txt rule tailoring. A run
// of CJK, Thai, Lao, Khmer or Burmese text is one segment: this package has no
// word dictionaries. Returned slices retain the original text, including
// normalization variants and UTF-16 surrogate halves.
func Segments(text string) iter.Seq[SegmentData] {
	text = jsstring.Canonical(text)
	return func(yield func(SegmentData) bool) {
		decoded := text
		if !utf8.ValidString(text) {
			decoded = string(jsstring.ToUTF8(text))
		}
		scanner := words.FromString(tailoredWordRules(decoded))
		scanned := 0
		scanValue := func() string {
			end := scanned + len(scanner.Value())
			part := decoded[scanned:end]
			scanned = end
			return part
		}
		pending := ""
		offset, index := 0, 0
		emit := func(end int, like bool) bool {
			part := text[offset:end]
			result := SegmentData{Segment: part, Index: index, Input: text, IsWordLike: like}
			offset = end
			index += jsstring.Length(part)
			return yield(result)
		}
		for pending != "" || scanner.Next() {
			part := pending
			if part == "" {
				part = scanValue()
			}
			pending = ""
			start, end := offset, offset+len(part)
			for scanner.Next() {
				next := scanValue()
				if !joinWordRules(part, next) {
					pending = next
					break
				}
				end += len(next)
				part = decoded[start:end]
			}
			if !emit(end, ruleWordLike(part)) {
				return
			}
		}
	}
}
