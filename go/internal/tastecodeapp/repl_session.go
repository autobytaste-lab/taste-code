// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"strings"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

// saveManagedSessionWithRetention implements the save managed session with retention operation.
func saveManagedSessionWithRetention(store *session.SessionStore, sess *session.Session, handle session.SessionHandle) error {
	if store == nil || sess == nil {
		if sess != nil {
			return sess.SaveToPath(handle.Path)
		}
		return fmt.Errorf("session is nil")
	}
	return store.SaveSession(sess, handle)
}

// saveSessionWithRepository implements the save session with repository operation.
func saveSessionWithRepository(repo persist.Repository, handle persist.SessionHandle, sess *session.Session) error {
	if repo == nil || sess == nil {
		if sess != nil && strings.TrimSpace(sess.PersistencePath()) != "" {
			return sess.SaveToPath(sess.PersistencePath())
		}
		return fmt.Errorf("session is nil")
	}
	if handle.ID == "" {
		handle.ID = sess.SessionID
	}
	if handle.WorkspaceRoot == "" {
		handle.WorkspaceRoot = sess.WorkspaceRoot()
	}
	return repo.SaveSnapshot(context.Background(), handle, sess)
}

// appendSessionRepositoryOption implements the append session repository option operation.
func appendSessionRepositoryOption(options []runtimepkg.Option, repo persist.Repository, handle persist.SessionHandle) []runtimepkg.Option {
	if repo == nil {
		return options
	}
	return append(options, runtimepkg.WithSessionRepository(repo, handle))
}

// legacySessionHandleFromPersist implements the legacy session handle from persist operation.
func legacySessionHandleFromPersist(handle persist.SessionHandle) session.SessionHandle {
	legacy := session.SessionHandle{ID: strings.TrimSpace(handle.ID)}
	if handle.Backend == persist.BackendJSONL {
		legacy.Path = strings.TrimSpace(handle.URI)
	}
	if legacy.Path == "" && handle.Metadata != nil {
		legacy.Path = strings.TrimSpace(handle.Metadata["path"])
	}
	return legacy
}

// sessionURIForDisplay implements the session uri for display operation.
func sessionURIForDisplay(handle persist.SessionHandle, legacyPath string) string {
	if handle.Backend == persist.BackendJSONL && strings.TrimSpace(legacyPath) != "" {
		return strings.TrimSpace(legacyPath)
	}
	return strings.TrimSpace(handle.URI)
}

// sessionRefFromReference implements the session ref from reference operation.
func sessionRefFromReference(reference string, backend string) persist.SessionRef {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return persist.SessionRef{}
	}
	if isLatestSessionReference(reference) {
		return persist.SessionRef{Alias: reference}
	}
	if backend == persist.BackendJSONL && looksLikeSessionPath(reference) {
		return persist.SessionRef{URI: reference, AllowExplicitURI: true}
	}
	return persist.SessionRef{ID: reference}
}

// looksLikeSessionPath implements the looks like session path operation.
func looksLikeSessionPath(reference string) bool {
	return strings.ContainsAny(reference, `/\`) || strings.HasSuffix(reference, ".jsonl") || strings.HasSuffix(reference, ".json")
}

// isLatestSessionReference implements the is latest session reference operation.
func isLatestSessionReference(reference string) bool {
	switch strings.ToLower(strings.TrimSpace(reference)) {
	case "latest", "last", "recent":
		return true
	default:
		return false
	}
}

// managedSummariesFromPersist implements the managed summaries from persist operation.
func managedSummariesFromPersist(summaries []persist.SessionSummary) []session.ManagedSessionSummary {
	out := make([]session.ManagedSessionSummary, 0, len(summaries))
	for _, summary := range summaries {
		out = append(out, session.ManagedSessionSummary{
			ID:                  summary.ID,
			UpdatedAtMS:         summary.UpdatedAtMS,
			ModifiedEpochMillis: summary.ModifiedEpochMillis,
			MessageCount:        summary.MessageCount,
			ParentSessionID:     summary.ParentSessionID,
			BranchName:          summary.BranchName,
		})
	}
	return out
}

// sessionForkParentID implements the session fork parent id operation.
func sessionForkParentID(sess *session.Session) string {
	if sess == nil || sess.ForkInfo == nil {
		return ""
	}
	return sess.ForkInfo.ParentSessionID
}
