// Package nativeplatform provides operating-system queries and native clipboard transfers. Pig builds with CGO_ENABLED=0; Go callers use platform APIs or the X11 wire protocol directly.
package nativeplatform

// IsModifierPressed mirrors the helper's isModifierPressed(name): it reports whether the named modifier ("shift", "command", "control", or "option") is held right now. The native helper exists only on macOS, which this build does not target, so it always reports false.
func IsModifierPressed(string) bool { return false }
