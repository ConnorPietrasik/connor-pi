package wordsegmenter

import (
	"slices"
	"testing"
)

func TestSegmentsKeepsDictionaryScriptRunsWhole(t *testing.T) {
	// No word dictionaries: each CJK or Southeast Asian run is one segment.
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"日本語文章", []string{"日本語文章"}},
		{"สวัสดีครับ", []string{"สวัสดีครับ"}},
		{"hello 你好 world", []string{"hello", " ", "你好", " ", "world"}},
	} {
		var got []string
		for segment := range Segments(tc.text) {
			got = append(got, segment.Segment)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("Segments(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestICUWordLikeRuleStatus(t *testing.T) {
	// Pinned ICU 78.3/Unicode 17 Intl.Segmenter observations. General Letter/Number categories alone lose Other_Number exclusions and ALetter symbols.
	for _, tc := range []struct {
		text string
		want []bool
	}{
		{"².", []bool{false, false}},
		{"½.", []bool{false, false}},
		{"Ⅷ.", []bool{true, false}},
		{"Ⓐ!", []bool{true, false}},
		{"׳", []bool{true}},
		{"1️⃣!", []bool{true, false}},
		{"\u0345", []bool{false}},
	} {
		t.Run(tc.text, func(t *testing.T) {
			var got []bool
			for segment := range Segments(tc.text) {
				got = append(got, segment.IsWordLike)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("word statuses=%v want=%v", got, tc.want)
			}
		})
	}
}
