// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package ports defines the dependency contracts used by the runtime
// application layer. Implementations live in outer adapter packages.
package ports

import (
	"context"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// Provider supplies model metadata, token estimates, and assistant streams.
// api.Client satisfies this contract, while tests and alternate transports can
// provide smaller adapters without changing the runtime application layer.
type Provider interface {
	SendMessage(context.Context, []types.ConversationMessage, api.SendOptions) (<-chan types.AssistantEvent, error)
	GenerateText(context.Context, []types.ConversationMessage, api.SendOptions) (string, error)
	EstimateTokens([]types.ConversationMessage) int
	Provider() config.Provider
	Model() string
	EffectiveContextWindow() uint32
	UsesLocalOpenAICompatibleAPI() bool
}

var _ Provider = (*api.Client)(nil)
