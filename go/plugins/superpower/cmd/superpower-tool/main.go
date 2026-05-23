package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/plugins/superpower/superpowertool"
)

var version = "0.1.0"

func main() {
	if err := superpowertool.RunCLI(os.Stdin, os.Stdout, os.Stderr, version); err != nil {
		fmt.Fprintf(os.Stderr, "superpower tool error: %v\n", err)
		os.Exit(1)
	}
}
