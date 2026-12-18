package cli

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func TestPackageAutoloadStartupThemes(t *testing.T) {
	f := newPackageProcessFixture(t, `throw new Error('unexpected process');`)
	root := filepath.Join(f.agent, "npm", "node_modules", "one")
	writePackageResource(t, filepath.Join(root, "package.json"), `{"name":"one","version":"1.0.0"}`)
	for _, name := range []string{"foo", "bar"} {
		writePackageResource(t, filepath.Join(root, "themes", name+".json"), `{}`)
	}
	if err := f.settings.SetPackages([]codingagent.PackageSource{{Source: "npm:one", Autoload: new(false), Themes: []string{"+themes/foo.json"}}}); err != nil {
		t.Fatal(err)
	}
	got := collectStartupThemePaths(f.cwd, f.agent, f.settings)
	want := []string{filepath.Join(root, "themes/foo.json")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("startup themes=%v want=%v", got, want)
	}
}
