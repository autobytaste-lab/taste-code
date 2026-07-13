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

// newAutoByTasteerverFixture implements the new AutoByTaste server fixture operation.
func newAutoByTasteerverFixture(t *testing.T) (*Server, string, Project) {
	t.Helper()
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time { return now }
	auth := NewAuthService(repo, clock)
	owner, _ := auth.BootstrapOwner(ctx)
	pairing, _ := auth.StartPairing(ctx, owner.ID, "test")
	credential, _, _ := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	projects := NewProjectService(repo, clock)
	project, err := projects.OpenProject(ctx, t.TempDir(), "Demo")
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	audit := NewAuditService(repo, clock, 0)
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: audit, Projects: projects, Workers: NewWorkerManager(repo, clock), Sandbox: NewDefaultSandboxAdapter(), Runtime: NewMemoryRuntimeBridge(clock), AutoByTaste: NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), audit, clock)})
	return server, credential, project
}

// TestServerAutoByTastetartMilestoneAndApprove verifies the behavior covered by server
// AutoByTaste start milestone and approve.
func TestServerAutoByTastetartMilestoneAndApprove(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"brainstorming","args":"make sign-in easier"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	var state AutoByTasteProjectState
	if err := json.Unmarshal(startRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if state.Skill != "brainstorming" || state.NextRequired != "context_explored" || state.Requirement != "make sign-in easier" {
		t.Fatalf("unexpected state: %#v", state)
	}

	badReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/milestones", bytes.NewBufferString(`{"milestone":"design_approved"}`))
	badReq.Header.Set("Authorization", "Bearer "+credential)
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusConflict {
		t.Fatalf("bad milestone status = %d body=%s", badRec.Code, badRec.Body.String())
	}
	if !strings.Contains(badRec.Body.String(), "AutoByTaste_milestone_blocked") {
		t.Fatalf("expected validation body, got %s", badRec.Body.String())
	}
}

// TestServerAutoByTastetartThenFetchReturnsActiveState verifies the behavior covered by server
// AutoByTaste start then fetch returns active state.
func TestServerAutoByTastetartThenFetchReturnsActiveState(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)

	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"brainstorming"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}

	fetchReq := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste", nil)
	fetchReq.Header.Set("Authorization", "Bearer "+credential)
	fetchRec := httptest.NewRecorder()
	server.ServeHTTP(fetchRec, fetchReq)
	if fetchRec.Code != http.StatusOK {
		t.Fatalf("fetch status = %d body=%s", fetchRec.Code, fetchRec.Body.String())
	}

	var state AutoByTasteProjectState
	if err := json.Unmarshal(fetchRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode fetch state: %v", err)
	}
	if !state.Active {
		t.Fatalf("expected active state after start, got %#v", state)
	}
	if state.ProjectID != project.ID {
		t.Fatalf("project id = %q, want %q", state.ProjectID, project.ID)
	}
	if state.Skill != "brainstorming" || state.NextRequired != "context_explored" {
		t.Fatalf("unexpected fetched state: %#v", state)
	}
}

// TestServerAutoByTasteEventsOnce verifies the behavior covered by server AutoByTaste events once.
func TestServerAutoByTasteEventsOnce(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	req := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/events?once=1", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "ready") {
		t.Fatalf("expected ready event, got %s", rec.Body.String())
	}
}

// TestServerAutoByTastetartTransformer verifies the behavior covered by server AutoByTaste
// start transformer.
func TestServerAutoByTastetartTransformer(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"transformer","args":"build pairing recovery"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	var state AutoByTasteProjectState
	if err := json.Unmarshal(startRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.Mode != "transformer" {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate || state.WorkflowStage != "spec" {
		t.Fatalf("unexpected transformer metadata: %#v", state)
	}
}

// TestServerAutoByTastetartTransformerModePayload verifies the behavior covered by server
// AutoByTaste start transformer mode payload.
func TestServerAutoByTastetartTransformerModePayload(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"brainstorming","mode":"transformer","args":"build pairing recovery"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	var state AutoByTasteProjectState
	if err := json.Unmarshal(startRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if state.Skill != "brainstorming" || state.Mode != "transformer" {
		t.Fatalf("unexpected transformer state: %#v", state)
	}
	if state.Requirement != "build pairing recovery" || !state.AutoClearSpecGate || state.WorkflowStage != "spec" {
		t.Fatalf("transformer metadata missing: %#v", state)
	}
}
