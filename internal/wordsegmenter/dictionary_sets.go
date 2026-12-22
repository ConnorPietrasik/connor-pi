// © 2016 and later: Unicode, Inc. and others.
// Copyright (C) 2006-2016, International Business Machines Corporation and others.
// ICU ComplexContext character sets; see LICENSES/Unicode-3.0.txt.

// Package wordsegmenter implements word segments used by the terminal editor.
package wordsegmenter

import "sort"

func complexContext(r rune) rune {
	i := sort.Search(len(complexContextRanges), func(i int) bool { return complexContextRanges[i][1] >= r })
	if i < len(complexContextRanges) && complexContextRanges[i][0] <= r {
		return complexContextRanges[i][2]
	}
	return 0
}
