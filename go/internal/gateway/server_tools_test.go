// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestServerExecutesToolForRuntimeSessionAndAudits verifies the behavior covered by server
// executes tool for runtime session and audits.
func TestServerExecutesToolForRuntimeSessionAndAudits(t *testing.T) {
	repo, _, credential, server := testGatewayServerWithAuth(t)
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	bridge.SetToolExecutor(staticToolExecutor{output: `{"content":"hello"}`})
	server.cfg.Runtime = bridge
	project, _ := NewProjectService(repo, time.Now).OpenProject(context.Background(), t.TempDir(), "Demo")
	session, _ := bridge.StartSession(context.Background(), project.ID, "")

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/sessions/"+string(session.ID)+"/tools", bytes.NewBufferString(`{"tool_name":"read_file","input":"{\"path\":\"/tmp/demo\"}"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var result ToolExecutionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.ToolName != "read_file" || result.Output != `{"content":"hello"}` {
		t.Fatalf("unexpected result: %#v", result)
	}
	events, err := repo.ListAuditEvents(context.Background(), 10)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(events) == 0 || events[0].Type != AuditToolOperation || events[0].Result != "success" {
		t.Fatalf("missing tool audit event: %#v", events)
	}
}
