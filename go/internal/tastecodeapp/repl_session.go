package tastecodeapp

import (
	"context"
	"fmt"
	"strings"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

func saveManagedSessionWithRetention(store *session.SessionStore, sess *session.Session, handle session.SessionHandle) error {
	if store == nil || sess == nil {
		if sess != nil {
			return sess.SaveToPath(handle.Path)
		}
		return fmt.Errorf("session is nil")
	}
	return store.SaveSession(sess, handle)
}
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
func appendSessionRepositoryOption(options []runtimepkg.Option, repo persist.Repository, handle persist.SessionHandle) []runtimepkg.Option {
	if repo == nil {
		return options
	}
	return append(options, runtimepkg.WithSessionRepository(repo, handle))
}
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
func sessionURIForDisplay(handle persist.SessionHandle, legacyPath string) string {
	if handle.Backend == persist.BackendJSONL && strings.TrimSpace(legacyPath) != "" {
		return strings.TrimSpace(legacyPath)
	}
	return strings.TrimSpace(handle.URI)
}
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
func looksLikeSessionPath(reference string) bool {
	return strings.ContainsAny(reference, `/\`) || strings.HasSuffix(reference, ".jsonl") || strings.HasSuffix(reference, ".json")
}
func isLatestSessionReference(reference string) bool {
	switch strings.ToLower(strings.TrimSpace(reference)) {
	case "latest", "last", "recent":
		return true
	default:
		return false
	}
}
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
func sessionForkParentID(sess *session.Session) string {
	if sess == nil || sess.ForkInfo == nil {
		return ""
	}
	return sess.ForkInfo.ParentSessionID
}
