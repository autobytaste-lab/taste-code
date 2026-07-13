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

// TestServerHealthAndAuthenticatedProjectFlow verifies the behavior covered by server health
// and authenticated project flow.
func TestServerHealthAndAuthenticatedProjectFlow(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, err := auth.BootstrapOwner(ctx)
	if err != nil {
		t.Fatalf("BootstrapOwner: %v", err)
	}
	pairing, err := auth.StartPairing(ctx, owner.ID, "test")
	if err != nil {
		t.Fatalf("StartPairing: %v", err)
	}
	credential, _, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil {
		t.Fatalf("CompletePairing: %v", err)
	}

	server := NewServer(ServerConfig{
		Repository:  repo,
		Auth:        auth,
		Audit:       NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour),
		Projects:    NewProjectService(repo, func() time.Time { return now }),
		Workers:     NewWorkerManager(repo, func() time.Time { return now }),
		Sandbox:     NewDefaultSandboxAdapter(),
		BindAddress: "0.0.0.0:8766",
		Version:     "test-version",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/gateway/health", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d body=%s", rec.Code, rec.Body.String())
	}

	body := bytes.NewBufferString(`{"workspace_path":"` + t.TempDir() + `","display_name":"Demo"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/gateway/projects", body)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("project status = %d body=%s", rec.Code, rec.Body.String())
	}
	var project Project
	if err := json.Unmarshal(rec.Body.Bytes(), &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.ID == "" || project.ActiveWorkerID == "" {
		t.Fatalf("project missing id or worker: %#v", project)
	}
}

// TestServerRejectsUnauthenticatedProjectCreate verifies the behavior covered by server
// rejects unauthenticated project create.
func TestServerRejectsUnauthenticatedProjectCreate(t *testing.T) {
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	server := NewServer(ServerConfig{Repository: repo, Auth: NewAuthService(repo, func() time.Time { return now }), Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter()})

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects", bytes.NewBufferString(`{"workspace_path":"/tmp","display_name":"Demo"}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
