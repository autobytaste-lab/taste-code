// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// AutoByTaste conversation preflight and inference tests.
package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

// TestAutoByTasteAssistantPreflightBlocksImplementation verifies the behavior covered by
// AutoByTaste assistant preflight blocks implementation.
func TestAutoByTasteAssistantPreflightBlocksImplementation(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	blocked := state.CheckAssistantText("I will implement this by editing the runtime now.")
	if !blocked.Blocked {
		t.Fatalf("assistant implementation text should be blocked")
	}
}

// TestRuntimeInfersAutoByTastepecFromToolResult verifies the behavior covered by runtime
// infers AutoByTaste spec from tool result.
func TestRuntimeInfersAutoByTastepecFromToolResult(t *testing.T) {
	sess := session.New()
	r := New(sess, newConversationTestClient(t, "http://127.0.0.1:9"))
	r.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	state := r.InferAutoByTasteFromToolResult("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md"}`, "wrote file")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec_written not inferred")
	}
	if got := r.AutoByTastetate().SpecPath; got != "docs/AutoByTaste/specs/2026-05-08-demo-design.md" {
		t.Fatalf("persisted spec path = %q", got)
	}
}

// TestRuntimeInfersAutoByTasteApprovalFromUserTurn verifies the behavior covered by runtime
// infers AutoByTaste approval from user turn.
func TestRuntimeInfersAutoByTasteApprovalFromUserTurn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Ready for writing-plans."}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	r := New(sess, newConversationTestClient(t, server.URL))
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	r.SetAutoByTastetate(state)

	if _, err := r.RunTurn(context.Background(), "approved, proceed"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	got := r.AutoByTastetate()
	if got.Status != AutoByTastetatusCleared || got.Blocked {
		t.Fatalf("state not cleared: status=%q blocked=%v", got.Status, got.Blocked)
	}
	if !got.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing_plans_ready not inferred")
	}
}
