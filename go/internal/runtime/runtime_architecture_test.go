// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

const runtimeFileLineBudget = 1000

// TestRuntimeFilesStayFocused protects the maintainability boundary established
// by the layered runtime refactor. Generated files have separate constraints.
func TestRuntimeFilesStayFocused(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read runtime package: %v", err)
	}

	var overBudget []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, "zz_generated") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		lines := bytes.Count(data, []byte{'\n'})
		if len(data) > 0 && data[len(data)-1] != '\n' {
			lines++
		}
		if lines > runtimeFileLineBudget {
			overBudget = append(overBudget, fmt.Sprintf("%s (%d lines)", name, lines))
		}
	}

	sort.Strings(overBudget)
	if len(overBudget) > 0 {
		t.Fatalf("runtime files exceed the %d-line budget:\n%s", runtimeFileLineBudget, strings.Join(overBudget, "\n"))
	}
}
