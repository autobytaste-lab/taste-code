// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package persist defines backend-neutral session persistence contracts.
package persist

import (
	"context"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	// BackendJSONL identifies the local JSONL file-backed repository.
	BackendJSONL = "jsonl"
	// BackendSQLite identifies the local SQLite-backed repository.
	BackendSQLite = "sqlite"
	// BackendPostgres identifies the Postgres-backed repository.
	BackendPostgres = "postgres"
	// BackendBadger identifies the Badger-backed local repository.
	BackendBadger = "badger"
)

// Repository persists logical conversation sessions behind interchangeable
// storage backends. Archive removes a session from active Load/List results;
// adapters may either move archived data out of the active store or retain it
// with archived status for IncludeArchived queries. Delete is the hard-removal
// operation and must remove backend-owned rows/files for that session.
type Repository interface {
	Create(ctx context.Context, req CreateSessionRequest) (LoadedSession, error)
	Load(ctx context.Context, ref SessionRef) (LoadedSession, error)
	List(ctx context.Context, query ListSessionsQuery) ([]SessionSummary, error)
	SaveSnapshot(ctx context.Context, handle SessionHandle, sess *sessionpkg.Session) error
	AppendMessage(ctx context.Context, handle SessionHandle, msg types.ConversationMessage) error
	AppendPrompt(ctx context.Context, handle SessionHandle, entry sessionpkg.SessionPromptEntry) error
	Fork(ctx context.Context, handle SessionHandle, req ForkSessionRequest) (LoadedSession, error)
	Archive(ctx context.Context, handle SessionHandle) error
	Delete(ctx context.Context, handle SessionHandle) error
	Prune(ctx context.Context, query PruneSessionsQuery) error
}

// SessionHandle identifies a logical session in a backend-neutral way.
type SessionHandle struct {
	ID            string
	WorkspaceRoot string
	Backend       string
	URI           string
	Metadata      map[string]string
}

// SessionRef resolves a session by logical ID, alias, or explicit backend URI.
type SessionRef struct {
	ID               string
	Alias            string
	URI              string
	AllowExplicitURI bool
}

// LoadedSession is a session plus the backend handle used to load it.
type LoadedSession struct {
	Handle  SessionHandle
	Session *sessionpkg.Session
}

// SessionSummary is the backend-neutral chat-history projection.
type SessionSummary struct {
	ID                    string
	WorkspaceRoot         string
	CreatedAtMS           uint64
	UpdatedAtMS           uint64
	ModifiedEpochMillis   uint64
	MessageCount          int
	UserMessageCount      int
	AssistantMessageCount int
	Title                 string
	Preview               string
	ParentSessionID       *string
	BranchName            *string
	Active                bool
	Status                string
}

// CreateSessionRequest carries optional metadata for a new session.
type CreateSessionRequest struct {
	WorkspaceRoot string
	SessionID     string
	Title         string
	Model         string
	Metadata      map[string]string
}

// ListSessionsQuery filters repository list operations.
type ListSessionsQuery struct {
	WorkspaceRoot   string
	ActiveSessionID string
	Limit           int
	// IncludeArchived requests archived sessions when the backend can enumerate
	// them. File-backed archive storage may be non-enumerable by design.
	IncludeArchived bool
}

// ForkSessionRequest carries fork metadata.
type ForkSessionRequest struct {
	BranchName string
}

// PruneSessionsQuery controls history retention pruning.
type PruneSessionsQuery struct {
	Limit          int
	KeepSessionIDs []string
}
