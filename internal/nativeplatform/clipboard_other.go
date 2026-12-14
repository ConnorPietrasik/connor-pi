//go:build !linux && !darwin

package nativeplatform

// Ports packages/tui/src/native-platform.ts (getNativePlatformHelper returns undefined on platforms with no helper).

func platformClipboard() *NativeClipboard { return nil }
