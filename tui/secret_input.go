package tui

import (
	"strings"

	"github.com/Pi-in-Go/PiG/internal/weburl"
)

// webLink is login-dialog.ts webLink: text as a terminal hyperlink to url when that is a web URL, else plain text.
func webLink(text, url string) string {
	target, ok := weburl.WebURL(url)
	if !ok {
		return text
	}
	return Hyperlink(text, target)
}

const secretInputSuffixCharacters = 4 // pig divergence (D80): reveal only the final four characters of inputs longer than four.
const secretInputMaxDots = 8          // pig divergence (D80): bound the preview independently of input length; the counter reports the full length.
const secretInputHint = "Input hidden (PiG default). Show like Pi: /settings → Mask secret input"

// SecretInputPreview returns a bounded masked preview and the number of user-perceived characters. Inputs shorter than five characters reveal no suffix.
func SecretInputPreview(value string) (string, int) {
	segments := graphemeSegments(value)
	count := len(segments)
	hidden, suffix := count, ""
	if count > secretInputSuffixCharacters {
		hidden -= secretInputSuffixCharacters
		suffix = value[segments[hidden].Start:]
	}
	return strings.Repeat("•", min(hidden, secretInputMaxDots)) + suffix, count
}

// RedactSecretInput removes a submitted input and its trimmed credential form from an authentication diagnostic. It does not modify credentials or persist the input.
func RedactSecretInput(text, value string) string {
	for _, candidate := range []string{value, strings.TrimSpace(value)} {
		if candidate != "" {
			masked, _ := SecretInputPreview(candidate)
			text = strings.ReplaceAll(text, candidate, masked)
		}
	}
	return text
}

func loginKeyHint(action TUIKeybinding, description string) string {
	key := FormatKeyText(strings.Join(GetTUIKeybindings().GetKeys(action), "/"), false)
	return ActiveTheme().Fg("dim", key) + ActiveTheme().Fg("muted", " "+description)
}

// LoginBrowserTarget is the URL login-dialog.ts showAuth opens in the browser: the normalized href of a web URL, empty for any other URL.
func LoginBrowserTarget(url string) string {
	target, _ := weburl.WebURL(url)
	return target
}