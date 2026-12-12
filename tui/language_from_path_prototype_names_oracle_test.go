package tui

import (
	"testing"
)

// D645, the file extension row. Pi's getLanguageFromPath looks the lowercased extension up in the plain object extToLang
// (packages/coding-agent/src/modes/interactive/theme/theme.ts:1062), so for the extensions constructor and __proto__ it returns a member inherited from
// Object.prototype (the Object function, Object.prototype itself), and highlightCode throws a TypeError for that value. PiG's table is a Go map: such a path has no
// language, like any other unknown extension. Every other member name of Object.prototype holds an upper-case letter, which the lowercased extension never
// equals. Each row holds PiG's language and whether Pi finds an inherited member, which the pinned Pi must do in this run.
var prototypeNamedPaths = []struct {
	path       string
	lang       string
	piInherits bool
}{
	{"notes.constructor", "", true},
	{"x.__proto__", "", true},
	{"a/b/c.constructor", "", true},
	{"Constructor.CONSTRUCTOR", "", true},
	{"NOTES.__PROTO__", "", true},
	{".constructor", "", true},
	{"constructor", "", true},
	{"__proto__", "", true},
	{"a.ts.constructor", "", true},
	{"a.constructor.ts", "typescript", false},
	{"constructor.go", "go", false},
	{"dir.constructor/file", "", false},
	{"a/b/constructor", "", false},
	{"notes.constructor ", "", false},
	{"notes.constructors", "", false},
	{"notes.proto", "protobuf", false},
	{"notes.toString", "", false},
	{"notes.tostring", "", false},
	{"notes.valueOf", "", false},
	{"notes.hasOwnProperty", "", false},
	{"notes.isPrototypeOf", "", false},
	{"notes.propertyIsEnumerable", "", false},
	{"notes.toLocaleString", "", false},
	{"notes.__defineGetter__", "", false},
	{"notes.__defineSetter__", "", false},
	{"notes.__lookupGetter__", "", false},
	{"notes.__lookupSetter__", "", false},
	{"notes.prototype", "", false},
	{"a.unknownext", "", false},
	{"a.ts", "typescript", false},
	{"", "", false},
}

func BenchmarkLanguageFromPath(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		for _, path := range [...]string{"a.ts", "notes.constructor", "x.__proto__", "a.unknownext"} {
			LanguageFromPath(path)
		}
	}
}
