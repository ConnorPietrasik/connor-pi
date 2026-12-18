package ai

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/jsonparse"
)

func validatedRecordCorpus() []string {
	corpus := []string{
		``, ` `, `{}`, `[]`, `null`, `0`, `-0`, `1.5`, `"s"`, `{"a":1}`, `{"a":1,"a":2}`, `{"a":"\u00e9\ud800"}`, `{"a":"\ud800"}`,
		"{\"a\":\"\xff\xfe\"}", "\xef\xbb\xbf{}", `{"a":1e400}`, `{"a":-1e400}`, `{"a":1e-400}`, `{"a":1E5}`, `[1.7976931348623157e308]`,
		`{"a":` + strings.Repeat("9", 300) + `}`, `{"a":` + strings.Repeat("9", 309) + `}`, `{"a":-` + strings.Repeat("9", 400) + `}`,
		`{"a":"` + strings.Repeat("9", 400) + `"}`, `{"a":"\"1e400"}`, `{"a":"\\"}`, `{"a":1} x`, `{"a":}`, `{"a":01}`, `{"a":1.}`, `{"a":.5}`,
		`{"a":NaN}`, `{"a":"x"`, `{"a":"\x"}`, `{"a":"\q\u12"}`, "{\"a\":\"line\nbreak\"}", "{\"a\":\"\x01\"}",
		strings.Repeat("[", 10001) + strings.Repeat("]", 10001), strings.Repeat("[", 9999) + strings.Repeat("]", 9999),
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`,
		`{"choices":[{"index":0,"delta":{"content":"a"},"finish_reason":null}]}`,
	}
	random := rand.New(rand.NewPCG(3, 4))
	pieces := []string{`{`, `}`, `[`, `]`, `"a"`, `:`, `,`, `1`, `-`, `e`, `9`, `.`, `"\u0041"`, `"\\"`, `"\x"`, `true`, `null`, ` `, `"`, `400`, `E`, `+`}
	for range 20000 {
		var text strings.Builder
		for range 1 + random.IntN(12) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		corpus = append(corpus, text.String())
	}
	return corpus
}

// anthropicParseJSONByValidate is anthropicParseJSON before it reported encoding/json's acceptance: jsonparse.Validate of the text, then of its repair.
func anthropicParseJSONByValidate(data string) (string, error) {
	err := jsonparse.Validate([]byte(data))
	if err == nil {
		return data, nil
	}
	repaired := repairJSON(data)
	if repaired == data {
		return "", err
	}
	if err := jsonparse.Validate([]byte(repaired)); err != nil {
		return "", err
	}
	return repaired, nil
}

// anthropicParseJSON returns the text and error parseJsonWithRepair's port returned, and valid is json.Valid of that text: true only for text encoding/json accepts, which JSON.parse's acceptance does not imply (nesting past encoding/json's limit).
func TestAnthropicParseJSONReportsEncodingJSONValidity(t *testing.T) {
	invalidAccepted := 0
	for _, data := range validatedRecordCorpus() {
		text, valid, err := anthropicParseJSON(data)
		wantText, wantErr := anthropicParseJSONByValidate(data)
		if text != wantText || (err == nil) != (wantErr == nil) || (err != nil && err.Error() != wantErr.Error()) {
			t.Fatalf("anthropicParseJSON(%.80q) = %.80q, %v; want %.80q, %v", data, text, err, wantText, wantErr)
		}
		if valid != (err == nil && json.Valid([]byte(text))) {
			t.Fatalf("anthropicParseJSON(%.80q) valid = %v, json.Valid of %.80q = %v", data, valid, text, json.Valid([]byte(text)))
		}
		if err == nil && !valid {
			invalidAccepted++
		}
	}
	if invalidAccepted == 0 {
		t.Fatal("no text that JSON.parse accepts and encoding/json rejects: the corpus does not exercise valid = false")
	}
}

// For text json.Valid accepts, the observer's skip check without the validation answers as the check with it, for both representations.
func TestValidJSONParsesAsValueAgreesOnValidText(t *testing.T) {
	checked, fast := 0, 0
	for _, text := range validatedRecordCorpus() {
		if !json.Valid([]byte(text)) {
			continue
		}
		checked++
		want := jsonParsesAsValue([]byte(text))
		if got := validJSONParsesAsValue(text); got != want {
			t.Fatalf("validJSONParsesAsValue(%.80q) = %v, jsonParsesAsValue = %v", text, got, want)
		}
		if got := validJSONParsesAsValue([]byte(text)); got != want {
			t.Fatalf("validJSONParsesAsValue([]byte(%.80q)) = %v, jsonParsesAsValue = %v", text, got, want)
		}
		if want {
			fast++
		}
	}
	if checked < 100 || fast == checked {
		t.Fatalf("checked %d valid texts, %d skippable: the corpus does not exercise both answers", checked, fast)
	}
}
