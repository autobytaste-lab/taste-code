// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/tastecodeapp"
)

// main is the executable entry point for this command.
func main() {
	tastecodeapp.Main(os.Args)
}
