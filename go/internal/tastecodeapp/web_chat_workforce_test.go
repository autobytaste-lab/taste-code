// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/runtimestore"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestPersistWorkforceTeamCompletionForStateSavesSummaryToRepository(t *testing.T) {
	workspaceRoot := t.TempDir()
	repo, err := jsonlrepo.FromDataDir(t.TempDir(), workspaceRoot)
	if err != nil {
		t.Fatalf("jsonl FromDataDir: %v", err)
	}
	loaded, err := repo.Create(context.Background(), persist.CreateSessionRequest{
		WorkspaceRoot: workspaceRoot,
		SessionID:     "chat-workforce-summary",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	loaded.Session.Messages = append(loaded.Session.Messages, types.NewUserText("please assemble an agent team"))
	if err := repo.SaveSnapshot(context.Background(), loaded.Handle, loaded.Session); err != nil {
		t.Fatalf("SaveSnapshot seed: %v", err)
	}

	manager := newWebChatManager(webChatManagerOptions{BaseCWD: workspaceRoot})
	state := &webChatRuntime{
		chatID:     "chat-1",
		session:    loaded.Session,
		repo:       repo,
		repoHandle: loaded.Handle,
	}
	team := tui.BubbleREPLTeamStatus{
		TeamID: "team-42",
		Name:   "Brainstorming Team",
		Status: "completed",
		Summary: tui.BubbleREPLTeamSummary{
			Completed: 2,
		},
		Orchestration: tui.BubbleREPLTeamOrchestration{
			Status:        "completed",
			ResultSummary: "Recommended next step: ship the orchestrator summary into chat history.",
		},
		Agents: []tui.BubbleREPLAgentStatus{
			{Name: "planner", Status: "completed", ResultSummary: "mapped the UX gap"},
			{Name: "implementer", Status: "completed", ResultSummary: "patched persistence"},
		},
	}

	messageText := formatWorkforceTeamCompletionMessage(team)
	manager.persistWorkforceTeamCompletionForState(state, team.TeamID, messageText)

	reloaded, err := repo.Load(context.Background(), persist.SessionRef{ID: loaded.Session.SessionID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := len(reloaded.Session.Messages), 2; got != want {
		t.Fatalf("message count = %d, want %d", got, want)
	}
	persisted := reloaded.Session.Messages[1].TextContent()
	for _, want := range []string{
		"Agent team `Brainstorming Team` finished with status `completed`.",
		"Recommended next step: ship the orchestrator summary into chat history.",
		"- planner: completed — mapped the UX gap",
		workforceTeamCompletionMarker(team.TeamID),
	} {
		if !strings.Contains(persisted, want) {
			t.Fatalf("persisted summary missing %q:\n%s", want, persisted)
		}
	}
}

func TestPersistReferenceSkipsSelfMapping(t *testing.T) {
	workspaceRoot := t.TempDir()
	runtimeStore, err := runtimestore.OpenWithoutMigration(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("OpenWithoutMigration: %v", err)
	}
	defer runtimeStore.Close()
	manager := newWebChatManager(webChatManagerOptions{
		BaseCWD:      workspaceRoot,
		RuntimeStore: runtimeStore,
	})
	stateRepo, err := jsonlrepo.FromDataDir(t.TempDir(), workspaceRoot)
	if err != nil {
		t.Fatalf("jsonl FromDataDir: %v", err)
	}
	loaded, err := stateRepo.Create(context.Background(), persist.CreateSessionRequest{
		WorkspaceRoot: workspaceRoot,
		SessionID:     "same-id",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	state := &webChatRuntime{
		chatID:  "same-id",
		session: loaded.Session,
	}

	manager.persistReference("same-id", workspaceRoot, state)

	if got, found, err := runtimeStore.GetValue("web_chat_sessions", manager.sessionMapKey("same-id", workspaceRoot)); err != nil {
		t.Fatalf("GetValue: %v", err)
	} else if found {
		t.Fatalf("self mapping was persisted as %q", got)
	}
}
