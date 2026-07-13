// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package api provides the LLM API client abstraction and provider-specific
// adapters (Anthropic, OpenAI-compatible, LM Studio REST, vMLX) with streaming SSE response parsing,
// retry logic, prompt caching, and proxy support.
//
// # File layout
//
//	anthropic.go              — Anthropic Messages API adapter: auth, requests, retries, backoff
//	client.go                 — Client abstraction: provider dispatch, stream orchestration, token tracking
//	dotenv.go                 — .env file parsing with env-var precedence and directory walk-up
//	error.go                  — Error classification helpers (context-window exceeded, generic fatal)
//	http_client.go            — HTTP transport layer with proxy config from environment variables
//	lm_studio.go              — LM Studio native REST adapter for /api/v1/chat and /api/v1/models
//	mock_service.go           — Test doubles: mock LLM server for parity/scenario testing
//	openai_compat.go          — OpenAI-compatible API adapter (X.AI, DashScope, custom endpoints)
//	prompt_cache.go           — Request fingerprinting and cache hit/miss logic for Anthropic cache-control
//	provider_routing.go       — ProviderKind detection from model names; env-based overrides
//	request_types.go          — Shared request/response DTOs (MessageRequest, InputMessage, ToolDef, etc.)
//	sse.go                    — SSE event and delta structs parsed from LLM streaming responses
//	sse_parser.go             — Incremental SSE parser: buffers bytes, splits frames, emits typed events
//	vmlx.go                   — vMLX local OpenAI-compatible defaults and aliases
package api
