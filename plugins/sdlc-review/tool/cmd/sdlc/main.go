// Command sdlc is the review platform's command-line tool: project
// scaffolding and the fact collectors that feed review packets.
package main

import (
	"os"

	"sdlc/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
