// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package persist

import (
	"context"
	"fmt"
	"strings"
)

// CopyResult summarizes copying complete session snapshots between
// repositories.
type CopyResult struct {
	Imported int
	Skipped  int
}

// CopySnapshots copies every active session snapshot from source into target.
func CopySnapshots(ctx context.Context, source Repository, target Repository, workspaceRoot string, targetBackend string) (CopyResult, error) {
	var result CopyResult
	if source == nil {
		return result, fmt.Errorf("source repository is nil")
	}
	if target == nil {
		return result, fmt.Errorf("target repository is nil")
	}
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	summaries, err := source.List(ctx, ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return result, err
	}
	for _, summary := range summaries {
		id := strings.TrimSpace(summary.ID)
		if id == "" {
			result.Skipped++
			continue
		}
		loaded, err := source.Load(ctx, SessionRef{ID: id})
		if err != nil {
			result.Skipped++
			continue
		}
		if loaded.Session == nil || strings.TrimSpace(loaded.Session.SessionID) == "" {
			result.Skipped++
			continue
		}
		handle := SessionHandle{
			ID:            loaded.Session.SessionID,
			WorkspaceRoot: firstNonEmptyString(strings.TrimSpace(loaded.Session.WorkspaceRoot()), workspaceRoot),
			Backend:       strings.TrimSpace(targetBackend),
		}
		if err := target.SaveSnapshot(ctx, handle, loaded.Session); err != nil {
			return result, err
		}
		result.Imported++
	}
	return result, nil
}

// firstNonEmptyString implements the first non empty string operation.
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
