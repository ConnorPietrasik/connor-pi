This package supplies the shared word segments for Input and Editor. `Segments` returns a sequence of `SegmentData` structs similar to `Intl.SegmentData` with word-level granularity. `Index` counts UTF-16 units. The segments retain the original spelling of the source text, including unpaired UTF-16 surrogate units.

This package applies Unicode 17 UAX #29 word rules from `github.com/clipperhouse/uax29/v2/words` with ICU 78.3 word rules tailoring. It has no word dictionaries: a run of CJK or Southeast Asian text is one segment.

`word_rules.go` implements ICU's `word.txt` rule tailoring: adding `Complex_Context - Extend - Control` to `ALetterPlus`, removing dictionary CJK and Hangul characters from `ALetter`, excluding Han from `Extend`, the CJK and Hangul chaining rules, and the rule status selection. The same-byte-width representatives of those rules feed the tailored character classes to the UAX rule scanner, but they do not replace the text exposed to callers.

The word-like set of scalar characters in `word_like_data.go` comes from the pinned ICU rule status oracle, not from general Letter and Number character categories. For example, superscripts are still not words, but circled Latin letters are word-like. Regenerate it with:

    node internal/wordsegmenter/generate_word_like.mjs
    gofmt -w internal/wordsegmenter/word_like_data.go

Sources for this package are pinned in `LICENSES/Unicode-3.0.txt`, `REUSE.toml` and `THIRD_PARTY_NOTICES.md`:

* ICU 78.3 word rule tailoring from `data/brkitr/rules/word.txt` of <https://github.com/unicode-org/icu/tree/release-78.3/icu4c/source>
* Unicode 17.0.0 property data from <https://www.unicode.org/Public/17.0.0/ucd/>
