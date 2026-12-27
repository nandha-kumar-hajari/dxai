// Command dxai starts coding agents with a safe, ready-made Setup.
package main

import (
	"os"

	"github.com/nandha-kumar-hajari/dxai/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:])) }
