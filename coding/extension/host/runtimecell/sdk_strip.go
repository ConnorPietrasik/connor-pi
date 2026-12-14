package runtimecell

import (
	"fmt"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// absentSDKNames names the languages whose SDK is in no build of this tree, so
// nothing can stage it and no manifest entry brings it back.
var absentSDKNames = map[string]string{
	"python": "The Python extension SDK",
	"rust":   "The Rust extension SDK",
	"lisp":   "The Lisp extension SDK",
}

// StrippedSDKError reports why this process cannot build an extension written
// in lang, or nil when it can.
//
// The Go SDK is a real strip: a Piglet Binary compiled with
// pig_strip_extension_sdk_go runs without it and the strip list can put it
// back, so the error names the manifest entry. The Python, Rust and Lisp SDKs
// are in no build of this tree at all, so their error says so instead of
// pointing at a strip entry that would change nothing.
//
// A language reports a strip only once something recorded it, because the
// record is what says this process runs without the SDK: pigsdk's shims record
// the three absent ones, and a binary that links none of them can still stage
// what it does carry.
func StrippedSDKError(lang string) error {
	var id, what string
	switch lang {
	case "go":
		id, what = pigstrip.ExtensionSDKGo, "The Go extension SDK"
	case "rust":
		id, what = pigstrip.ExtensionSDKRust, "The Rust extension SDK"
	case "python":
		id, what = pigstrip.ExtensionSDKPython, "The Python extension SDK"
	case "lisp":
		id, what = pigstrip.ExtensionSDKLisp, "The Lisp extension SDK"
	default:
		return nil
	}
	if !pigstrip.Has(pigstrip.ListFeatures, id) {
		return nil
	}
	if absent, ok := absentSDKNames[lang]; ok {
		return fmt.Errorf("%s is not part of this build", absent)
	}
	return pigstrip.Error(what, pigstrip.ListFeatures, id)
}
