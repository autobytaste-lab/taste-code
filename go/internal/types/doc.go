// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package types defines the shared data structures used across all TasteCode
// packages. It is the canonical source for message formats, event types,
// eviction policies, prompt-cache entries, and token usage tracking.
//
// # File layout
//
//	event.go               — AssistantEvent: typed stream events (text delta, tool use, tool result, usage, stop reason)
//	eviction_policy.go     — EvictionPolicy enum / constants shared between runtime and registry packages
//	hash.go                — Hash helpers for generating stable identifiers from workspace paths
//	message.go             — ConversationMessage, MessageBlock: the canonical message format stored in sessions and sent to LLMs
//	prompt_cache.go        — PromptCacheEntry / CacheControl: Anthropic cache-control metadata for request optimization
//	stream_event.go        — StreamEvent: raw SSE events before type coercion into AssistantEvent
//	usage.go               — TokenUsage / CostEstimate: per-request token breakdown (input, output, cache hits) and cost estimation
package types
