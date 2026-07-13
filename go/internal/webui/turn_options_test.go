// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"testing"
)

func TestContextWithTurnMode(t *testing.T) {
	ctx := ContextWithTurnMode(context.Background(), "  plan  ")
	if got := TurnModeFromContext(ctx); got != "plan" {
		t.Fatalf("TurnModeFromContext() = %q, want plan", got)
	}
}

func TestContextWithTurnModeEmptyPreservesContext(t *testing.T) {
	base := ContextWithTurnMode(context.Background(), "design")
	ctx := ContextWithTurnMode(base, "   ")
	if got := TurnModeFromContext(ctx); got != "design" {
		t.Fatalf("TurnModeFromContext() after empty override = %q, want design", got)
	}
}
