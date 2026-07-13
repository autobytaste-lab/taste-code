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
	"strings"
	"testing"
	"time"
)

// TestServerCreatesRuntimeSessionAndStreamsEvents verifies the behavior covered by server
// creates runtime session and streams events.
func TestServerCreatesRuntimeSessionAndStreamsEvents(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, _ := auth.BootstrapOwner(ctx)
	pairing, _ := auth.StartPairing(ctx, owner.ID, "test")
	credential, _, _ := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	project, _ := NewProjectService(repo, func() time.Time { return now }).OpenProject(ctx, t.TempDir(), "Demo")
	bridge := NewMemoryRuntimeBridge(func() time.Time { return now })
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter(), Runtime: bridge})

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/sessions", bytes.NewBufferString(`{"prompt":"hello"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session status = %d body=%s", rec.Code, rec.Body.String())
	}
	var session RuntimeSessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if session.ID == "" || session.ProjectID != project.ID {
		t.Fatalf("unexpected session: %#v", session)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/gateway/sessions/"+string(session.ID)+"/messages", bytes.NewBufferString(`{"text":"what changed?"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("message status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/gateway/sessions/"+string(session.ID)+"/events?once=1", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
}
