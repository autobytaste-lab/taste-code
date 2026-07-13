// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
)

// runWorkerState reads .tastecode/worker-state.json from the current working
// directory and prints it. Returns a non-empty error string when the file is
// missing, so that main() can format the error consistently (prose for text,
// JSON envelope for --output-format json).
func runWorkerState(format cli.OutputFormat) string {
	cwd, _ := os.Getwd()
	statePath := filepath.Join(cwd, ".tastecode", "worker-state.json")
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		return fmt.Sprintf("no worker state file found at %s — run a worker first", statePath)
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		return fmt.Sprintf("error reading worker state: %v", err)
	}

	if format == cli.OutputJSON {
		// Validate it parses as JSON before re-emitting
		var v interface{}
		if err := json.Unmarshal(data, &v); err != nil {
			return "worker state is not valid JSON"
		}
	}
	fmt.Print(string(data))
	return ""
}

// jsonString wraps a Go string in JSON quotes, escaping newlines, backslashes,
// and embedded double-quotes so the result is valid JSON when interpolated into
// hand-crafted JSON output (e.g., the export --output-format json path).
func jsonString(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b = append(b, '\\', '\\')
		case '"':
			b = append(b, '\\', '"')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			b = append(b, s[i])
		}
	}
	b = append(b, '"')
	return string(b)
}
