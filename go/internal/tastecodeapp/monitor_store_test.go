// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"encoding/json"
	"testing"
	"time"

	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

func TestFromMonitorRowsPreservesRequestCounts(t *testing.T) {
	rows := fromMonitorRows([]monitorpkg.TokenUsageTotal{
		{Provider: "anthropic", Model: "claude-test", InputTokens: 100, OutputTokens: 40, TotalTokens: 140, Requests: 3},
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one row", rows)
	}
	if rows[0].Requests != 3 {
		t.Fatalf("Requests = %d, want 3", rows[0].Requests)
	}
}

func TestFromMonitorRowsDefaultsMissingRequestCount(t *testing.T) {
	rows := fromMonitorRows([]monitorpkg.TokenUsageTotal{
		{Provider: "anthropic", Model: "claude-test", InputTokens: 100, OutputTokens: 40, TotalTokens: 140},
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one row", rows)
	}
	if rows[0].Requests != 1 {
		t.Fatalf("Requests = %d, want 1", rows[0].Requests)
	}
}

func TestProviderUsageCallbackOpensMonitorStoreAfterStartup(t *testing.T) {
	cwd := t.TempDir()
	lazyStore := newLazyReadOnlyMonitorStore(cwd, nil)
	defer lazyStore.Close()
	callback := providerUsageCallback(lazyStore, nil, nil)

	if got := callback(); len(got) != 0 {
		t.Fatalf("usage before store exists = %+v, want empty", got)
	}

	store, err := monitorpkg.OpenStore(monitorpkg.DefaultStorePath(cwd))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()
	if err := store.UpsertRuntime("runtime-1", monitorpkg.RuntimeHelloPayload{Workspace: cwd}, time.Now()); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	payload, err := json.Marshal(monitorpkg.EventPayload{
		Kind: "llm_usage",
		Attributes: map[string]any{
			"provider":      "anthropic",
			"model":         "claude-test",
			"input_tokens":  12,
			"output_tokens": 8,
			"total_tokens":  20,
		},
	})
	if err != nil {
		t.Fatalf("Marshal payload: %v", err)
	}
	if err := store.RecordEvent(monitorpkg.Envelope{
		Version:   monitorpkg.ProtocolVersion,
		RuntimeID: "runtime-1",
		Sequence:  1,
		SentAt:    time.Now(),
		Type:      monitorpkg.MessageTurnEvent,
		Payload:   payload,
	}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}

	got := callback()
	if len(got) != 1 {
		t.Fatalf("usage after store appears = %+v, want one provider", got)
	}
	if got[0].Provider != "anthropic" || got[0].InputTokens != 12 || got[0].OutputTokens != 8 || got[0].TotalTokens != 20 || got[0].Requests != 1 {
		t.Fatalf("usage summary = %+v, want anthropic 12/8/20 requests=1", got[0])
	}
}

func TestProviderUsageCallbackIncludesLiveTelemetry(t *testing.T) {
	live := newLiveProviderUsageAggregator()
	callback := providerUsageCallback(nil, live, nil)
	if err := live.Record(runtimepkg.TelemetryEvent{SessionTraceRecord: &runtimepkg.SessionTraceRecord{
		Name: "llm_usage",
		Attributes: map[string]interface{}{
			"provider":      "anthropic",
			"model":         "claude-test",
			"input_tokens":  11,
			"output_tokens": 7,
			"total_tokens":  18,
		},
	}}); err != nil {
		t.Fatalf("Record: %v", err)
	}

	got := callback()
	if len(got) != 1 {
		t.Fatalf("live usage = %+v, want one provider", got)
	}
	if got[0].Provider != "anthropic" || got[0].InputTokens != 11 || got[0].OutputTokens != 7 || got[0].TotalTokens != 18 || got[0].Requests != 1 {
		t.Fatalf("live usage summary = %+v, want anthropic 11/7/18 requests=1", got[0])
	}
}
