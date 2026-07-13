// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import "crypto/rand"

// MakeToolCallID generates a unique tool call identifier using crypto/rand.
// Analogous to vLLM's make_tool_call_id().
func MakeToolCallID() string {
	const hexChars = "0123456789abcdef"
	b := make([]byte, 24)
	randBytes := make([]byte, 12)
	_, _ = rand.Read(randBytes)
	for i, rb := range randBytes {
		b[i*2] = hexChars[rb&0x0f]
		b[i*2+1] = hexChars[(rb>>4)&0x0f]
	}
	return "call_" + string(b)
}
