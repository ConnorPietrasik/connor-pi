package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/source"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// temporaryNpmPackageFixture installs npm:example 1.0.0 as a cached temporary package and returns the root a resolution must return.
func temporaryNpmPackageFixture(t *testing.T, f packageProcessFixture) string {
	t.Helper()
	ref, err := source.Parse("npm:example", source.Options{Bare: source.BareReject})
	if err != nil {
		t.Fatal(err)
	}
	root, err := packagemanager.TemporaryPackagePath(f.agent, "npm", "")
	if err != nil {
		t.Fatal(err)
	}
	installed := packagemanager.NpmPackagePath(root, ref)
	writePackageResource(t, filepath.Join(installed, "package.json"), `{"name":"example","version":"1.0.0"}`)
	writePackageResource(t, filepath.Join(installed, "extensions", "index.ts"), "export default function() {};")
	return installed
}

// temporaryGitCheckoutFixture creates the cached temporary checkout of a git source and returns the root a resolution must return.
func temporaryGitCheckoutFixture(t *testing.T, f packageProcessFixture, input string) string {
	t.Helper()
	ref, err := source.Parse(input, source.Options{Bare: source.BareReject})
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := packagemanager.TemporaryGitCheckoutPath(f.agent, ref)
	if err != nil {
		t.Fatal(err)
	}
	writePackageResource(t, filepath.Join(checkout, "extensions", "index.ts"), "export default function() {};")
	return checkout
}
