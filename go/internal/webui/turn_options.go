// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"strings"
)

type turnEconomyModeContextKey struct{}
type turnModeContextKey struct{}

// ContextWithTurnEconomyMode stores the per-turn economy mode requested by the UI.
func ContextWithTurnEconomyMode(ctx context.Context, mode string) context.Context {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return ctx
	}
	return context.WithValue(ctx, turnEconomyModeContextKey{}, mode)
}

// TurnEconomyModeFromContext returns the per-turn economy mode requested by the UI.
func TurnEconomyModeFromContext(ctx context.Context) string {
	mode, _ := ctx.Value(turnEconomyModeContextKey{}).(string)
	return strings.TrimSpace(mode)
}

// ContextWithTurnMode stores the UI workflow mode requested for this turn.
func ContextWithTurnMode(ctx context.Context, mode string) context.Context {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return ctx
	}
	return context.WithValue(ctx, turnModeContextKey{}, mode)
}

// TurnModeFromContext returns the UI workflow mode requested for this turn.
func TurnModeFromContext(ctx context.Context) string {
	mode, _ := ctx.Value(turnModeContextKey{}).(string)
	return strings.TrimSpace(mode)
}
