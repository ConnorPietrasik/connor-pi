module github.com/Pi-in-Go/PiG

go 1.27.0

// v0.5.0 cannot be installed with go install: its module source is larger than the Go module size limit. Use v0.5.1 or later.
retract v0.5.0

// Equal to .go-version, the one Go pin.
toolchain go1.27.4

require (
	github.com/Pi-in-Go/PiG/extensions/sdk v0.9.1-0.20261207163544-1213a97bbb07
	github.com/charmbracelet/x/ansi v0.11.7
	github.com/clipperhouse/uax29/v2 v2.7.0
	github.com/dlclark/regexp2 v1.12.0
	github.com/fsnotify/fsnotify v1.5.4
	github.com/gofrs/flock v0.13.0
	github.com/google/uuid v1.6.0
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4
	github.com/klauspost/compress v1.20.3
	github.com/mattn/go-runewidth v0.0.23
	github.com/rivo/uniseg v0.4.7
	github.com/stretchr/testify v1.12.1
	github.com/yuin/goldmark v1.8.5
	go.yaml.in/yaml/v3 v3.0.5 // direct
	golang.org/x/exp v0.0.0-20261106112924-d498a4c2cc9a
	golang.org/x/image v0.45.0
	golang.org/x/mod v0.42.0
	golang.org/x/net v0.62.0
	golang.org/x/sys v0.49.0 // direct
	golang.org/x/term v0.47.0
	golang.org/x/text v0.43.0
	golang.org/x/tools v0.52.0
)

require (
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
)
