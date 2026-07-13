// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

// Shared helper functions for test files.
// All *_test.go files in this package can use these without redefinition.

func ptrBool(v bool) *bool { return &v }

// ptrUint64 implements the ptr uint 64 operation.
func ptrUint64(v uint64) *uint64 { return &v }

// equalStrings implements the equal strings operation.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
