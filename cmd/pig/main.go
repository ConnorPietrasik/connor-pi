package main

import (
	"os"

	"github.com/Pi-in-Go/PiG/coding/cli"
)

// Ports packages/coding-agent/src/cli.ts

func main() {
	cli.Main(os.Args[1:], nil)
}
