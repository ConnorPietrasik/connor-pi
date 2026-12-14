package pigsdk

import "github.com/Pi-in-Go/PiG/internal/pigstrip"

// The Python, Rust and Lisp extension SDKs are in no build of this tree: their
// source trees are gone, so nothing stages them and a build that needs one
// reports that rather than a strip a Piglet manifest could undo.
//
// Each init still records its feature, because help reads that record: a
// process with no Python SDK must not advertise `--lang python`.
func init() {
	pigstrip.Strip(pigstrip.ListFeatures, pigstrip.ExtensionSDKPython)
	pigstrip.Strip(pigstrip.ListFeatures, pigstrip.ExtensionSDKRust)
	pigstrip.Strip(pigstrip.ListFeatures, pigstrip.ExtensionSDKLisp)
}

func pythonBundle() (sdkBundle, bool) { return sdkBundle{}, false }

func rustBundle() (sdkBundle, bool) { return sdkBundle{}, false }

func lispBundle() (sdkBundle, bool) { return sdkBundle{}, false }
