package cli

import "runtime"

// invalidFileURLMessage is the message the file URL parser answers an encoded separator with, per platform.
func invalidFileURLMessage() string {
	if runtime.GOOS == "windows" {
		return `File URL path must not include encoded \ or / characters`
	}
	return "File URL path must not include encoded / characters"
}
