package pigsdk

import "github.com/Pi-in-Go/PiG/internal/pigstrip"

// The SDK for this language is not part of this build, so nothing is staged and a build that needs it reports the strip.
func init() { pigstrip.Strip(pigstrip.ListFeatures, pigstrip.ExtensionSDKLisp) }

func lispBundle() (sdkBundle, bool) { return sdkBundle{}, false }
