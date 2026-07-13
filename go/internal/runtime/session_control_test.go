// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

// TestSessionStoreSaveSessionPrunesOldHistory verifies the behavior covered by session store
// save session prunes old history.
func TestSessionStoreSaveSessionPrunesOldHistory(t *testing.T) {
	workspace := t.TempDir()
	store, err := FromCwd(workspace)
	if err != nil {
		t.Fatalf("FromCwd: %v", err)
	}

	for i := 0; i < DefaultSessionHistoryRetained()+2; i++ {
		sess := session.New().WithWorkspaceRoot(workspace)
		sess.SessionID = fmt.Sprintf("session-%02d", i)
		sess.CreatedAtMS = uint64(i + 1)
		sess.UpdatedAtMS = uint64(i + 1)
		handle := store.CreateHandle(sess.SessionID)
		if err := store.SaveSession(sess, handle); err != nil {
			t.Fatalf("SaveSession(%d): %v", i, err)
		}
		// Ensure files have distinct mtimes even if semantic timestamps tie on a fast FS.
		time.Sleep(time.Millisecond)
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if got, want := len(summaries), DefaultSessionHistoryRetained(); got != want {
		t.Fatalf("expected %d retained sessions, got %d: %#v", want, got, summaries)
	}

	for i, summary := range summaries {
		want := fmt.Sprintf("session-%02d", DefaultSessionHistoryRetained()+1-i)
		if summary.ID != want {
			t.Fatalf("summary[%d] ID = %q, want %q", i, summary.ID, want)
		}
		if _, err := os.Stat(summary.Path); err != nil {
			t.Fatalf("retained session %s missing on disk: %v", summary.ID, err)
		}
	}
	for _, oldID := range []string{"session-00", "session-01"} {
		if _, err := store.ResolveManagedPath(oldID); err == nil {
			t.Fatalf("old session %s should have been pruned", oldID)
		}
	}
}

// TestSessionStorePruneSessionHistoryKeepsExplicitSession verifies the behavior covered by
// session store prune session history keeps explicit session.
func TestSessionStorePruneSessionHistoryKeepsExplicitSession(t *testing.T) {
	workspace := t.TempDir()
	store, err := FromCwd(workspace)
	if err != nil {
		t.Fatalf("FromCwd: %v", err)
	}

	for i := 0; i < 4; i++ {
		sess := session.New().WithWorkspaceRoot(workspace)
		sess.SessionID = fmt.Sprintf("session-%02d", i)
		sess.CreatedAtMS = uint64(i + 1)
		sess.UpdatedAtMS = uint64(i + 1)
		if err := sess.SaveToPath(store.CreateHandle(sess.SessionID).Path); err != nil {
			t.Fatalf("SaveToPath(%d): %v", i, err)
		}
	}

	if err := store.PruneSessionHistory(2, "session-00"); err != nil {
		t.Fatalf("PruneSessionHistory: %v", err)
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	ids := map[string]bool{}
	for _, summary := range summaries {
		ids[summary.ID] = true
	}
	for _, want := range []string{"session-00", "session-03"} {
		if !ids[want] {
			t.Fatalf("expected retained session %s in %#v", want, ids)
		}
	}
	for _, pruned := range []string{"session-01", "session-02"} {
		if ids[pruned] {
			t.Fatalf("%s should have been pruned: %#v", pruned, ids)
		}
	}
}
