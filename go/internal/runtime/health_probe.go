// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// runSessionHealthProbe verifies the tool executor is responsive after compaction by executing a non-destructive glob_search probe, returning nil if healthy or an error describing why the session appears broken.
package runtime

import (
	"context"
	"fmt"
)

// runSessionHealthProbe verifies the tool executor is responsive after compaction.
// Returns nil if healthy, or an error describing why the session appears broken.
func (r *ConversationRuntime) runSessionHealthProbe() error {
	// Check if we have basic session integrity: freshly compacted with no messages is normal
	if len(r.session.Messages) == 0 && r.session.Compaction != nil {
		return nil
	}

	// Verify tool executor is responsive with a non-destructive probe.
	// Using glob_search with a pattern that won't match anything.
	probeInput := `{"pattern": "*.health-check-probe-"}`
	_, err := r.toolExecutor.Execute(context.Background(), "glob_search", probeInput)
	if err != nil {
		return fmt.Errorf("tool executor probe failed: %w", err)
	}
	return nil
}
