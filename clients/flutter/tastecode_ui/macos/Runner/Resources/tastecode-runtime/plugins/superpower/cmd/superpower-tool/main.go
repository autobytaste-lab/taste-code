package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/plugins/AutoByTaste/AutoByTastetool"
)

var version = "0.1.0"

func main() {
	if err := AutoByTastetool.RunCLI(os.Stdin, os.Stdout, os.Stderr, version); err != nil {
		fmt.Fprintf(os.Stderr, "AutoByTaste tool error: %v\n", err)
		os.Exit(1)
	}
}
