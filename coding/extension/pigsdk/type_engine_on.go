//go:build !pig_strip_extension_sdk_go

package pigsdk

import (
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/typebox/engine"
)

// pig additive (D92): the Go SDK runs TypeBox's type engine in the host (the type.engine call); the Node SDK runs TypeBox itself. A build that embeds the Go SDK
// registers the host's engine, and a program that links the extension host without this package, or with the Go SDK stripped, registers none.
func init() {
	subprocess.SetTypeEngine(func() subprocess.TypeEngineSession { return engine.NewSession() })
}
