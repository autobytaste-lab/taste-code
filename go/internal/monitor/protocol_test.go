// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestEnvelopeValidateAcceptsRuntimeSnapshot verifies the behavior covered by envelope
// validate accepts runtime snapshot.
func TestEnvelopeValidateAcceptsRuntimeSnapshot(t *testing.T) {
	env := Envelope{
		Version:   ProtocolVersion,
		RuntimeID: "runtime-1",
		Sequence:  7,
		SentAt:    time.Date(2026, 5, 9, 12, 0, 0, 0, time.UTC),
		Type:      MessageRuntimeSnapshot,
		Payload: mustRawMessage(t, RuntimeSnapshotPayload{
			CPUPercent:     12.5,
			MemoryBytes:    1024,
			Goroutines:     9,
			UptimeSeconds:  30,
			ActiveSessions: 2,
			ActiveTools:    1,
		}),
	}
	if err := env.Validate(1024); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

// TestEnvelopeValidateRejectsBadVersion verifies the behavior covered by envelope validate
// rejects bad version.
func TestEnvelopeValidateRejectsBadVersion(t *testing.T) {
	env := Envelope{Version: 99, RuntimeID: "runtime-1", SentAt: time.Now(), Type: MessageRuntimeHello, Payload: json.RawMessage(`{}`)}
	err := env.Validate(1024)
	if err == nil || !strings.Contains(err.Error(), "unsupported monitor protocol version") {
		t.Fatalf("Validate() error = %v, want unsupported version", err)
	}
}

// TestEnvelopeValidateRejectsOversizedPayload verifies the behavior covered by envelope
// validate rejects oversized payload.
func TestEnvelopeValidateRejectsOversizedPayload(t *testing.T) {
	env := Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", SentAt: time.Now(), Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"` + strings.Repeat("x", 64) + `"}`)}
	err := env.Validate(16)
	if err == nil || !strings.Contains(err.Error(), "payload too large") {
		t.Fatalf("Validate() error = %v, want payload too large", err)
	}
}

// mustRawMessage implements the must raw message operation.
func mustRawMessage(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return raw
}
