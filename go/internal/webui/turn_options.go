package webui

import (
	"context"
	"strings"
)

type turnEconomyModeContextKey struct{}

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
