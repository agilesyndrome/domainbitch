// Command domainbitch researches and purchases domains.
package main

import (
	"os"

	"github.com/agilesyndrome/domainbitch/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
