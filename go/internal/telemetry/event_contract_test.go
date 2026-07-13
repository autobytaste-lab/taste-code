// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import (
	"encoding/json"
	"testing"
)

func TestTelemetryEventMarshalJSON(t *testing.T) {
	requestID := "req-123"
	tests := []struct {
		name  string
		event TelemetryEvent
		want  map[string]interface{}
	}{
		{
			name:  "request started",
			event: NewHTTPRequestStartedEvent("session-1", 2, "POST", "/messages", map[string]interface{}{"model": "test"}),
			want:  map[string]interface{}{"type": "http_request_started", "session_id": "session-1", "attempt": float64(2), "method": "POST", "path": "/messages"},
		},
		{
			name:  "request succeeded",
			event: NewHTTPRequestSucceededEvent("session-1", 2, "POST", "/messages", 200, &requestID, nil),
			want:  map[string]interface{}{"type": "http_request_succeeded", "status": float64(200), "request_id": "req-123"},
		},
		{
			name:  "request failed",
			event: NewHTTPRequestFailedEvent("session-1", 3, "POST", "/messages", "timeout", true, nil),
			want:  map[string]interface{}{"type": "http_request_failed", "error": "timeout", "retryable": true},
		},
		{
			name:  "analytics",
			event: NewAnalyticsTelemetryEvent(NewAnalyticsEvent("runtime", "turn").WithProperty("ok", true)),
			want:  map[string]interface{}{"type": "analytics", "namespace": "runtime", "action": "turn"},
		},
		{
			name:  "session trace",
			event: NewSessionTraceTelemetryEvent(SessionTraceRecord{SessionID: "session-1", Sequence: 4, Name: "tool_finished", TimestampMs: 123}),
			want:  map[string]interface{}{"type": "session_trace", "session_id": "session-1", "sequence": float64(4), "name": "tool_finished", "timestamp_ms": float64(123)},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data, err := json.Marshal(test.event)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			var got map[string]interface{}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			for key, want := range test.want {
				if got[key] != want {
					t.Errorf("%s = %#v, want %#v; event=%s", key, got[key], want, data)
				}
			}
		})
	}
}

func TestAnthropicRequestProfileRendersHeadersAndBody(t *testing.T) {
	identity := NewClientIdentity("tastecode", "1.2.3").WithRuntime("test")
	profile := NewAnthropicRequestProfile(identity).
		WithBeta("new-beta").
		WithBeta("new-beta").
		WithExtraBody("metadata", map[string]interface{}{"source": "test"})

	if got := identity.UserAgent(); got != "tastecode/1.2.3" {
		t.Fatalf("UserAgent = %q", got)
	}
	if len(profile.Betas) != 3 {
		t.Fatalf("duplicate beta was added: %#v", profile.Betas)
	}
	headers := profile.HeaderPairs()
	if len(headers) != 3 || headers[0][1] != DefaultAnthropicVersion || headers[1][1] != "tastecode/1.2.3" {
		t.Fatalf("unexpected headers: %#v", headers)
	}

	body, err := profile.RenderJSONBody(map[string]interface{}{"model": "test-model"})
	if err != nil {
		t.Fatalf("RenderJSONBody: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded["model"] != "test-model" || decoded["metadata"] == nil || decoded["betas"] == nil {
		t.Fatalf("profile fields were not merged: %#v", decoded)
	}
}
