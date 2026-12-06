package main

import (
	"os"

	"github.com/chitra404/driftwatch/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
