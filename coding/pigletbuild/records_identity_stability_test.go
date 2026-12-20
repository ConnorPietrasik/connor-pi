package pigletbuild

import (
	"testing"

	sourceref "github.com/Pi-in-Go/PiG/coding/source"
)

// A Piglet build record stores a local source's identity as spelled; comparison keys are applied where identities are compared, not where they are stored.
func TestRecordSourceIdentityBytesAreStable(t *testing.T) {
	t.Parallel()
	before, _, err := recordSource("local:./Pkg/Ext", sourceref.BareLocal, "/Work/Proj")
	if err != nil {
		t.Fatal(err)
	}
	after, _, err := recordSource("local:./Pkg/Ext", sourceref.BareLocal, "/Work/Proj")
	if err != nil || after != before {
		t.Fatalf("identity = %q, %v; want the unchanged %q", after, err, before)
	}
}
