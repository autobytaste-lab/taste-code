// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

func TestTextIsInternalWorkflowPromptLeak(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{
			name: "dynamic system boundary",
			text: "__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__\nKnowledge cutoff: 2024-06",
			want: true,
		},
		{
			name: "knowledge cutoff system prompt",
			text: "Knowledge cutoff: 2024-06\nCurrent date: 2026-07-29\n\nYou are an AI assistant.",
			want: true,
		},
		{
			name: "autobytaste quoted workflow prompt",
			text: "AutoByTaste: \"Load and run AutoByTaste software-development skills vendored from github.com/obra/AutoByTaste.\"",
			want: true,
		},
		{
			name: "gsd tool description",
			text: "Load GSD workflow assets and drive autonomous project planning.",
			want: true,
		},
		{
			name: "normal user request",
			text: "please fix the login button",
			want: false,
		},
		{
			name: "slash workflow remains visible command",
			text: "/gsd improve the project",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textIsInternalWorkflowPromptLeak(tt.text); got != tt.want {
				t.Fatalf("textIsInternalWorkflowPromptLeak() = %v, want %v", got, tt.want)
			}
		})
	}
}
