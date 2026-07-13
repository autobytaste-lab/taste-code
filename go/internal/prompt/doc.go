// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package prompt constructs system prompts and tool definitions injected into
// LLM API requests. The PromptBuilder assembles contextual information (git state,
// workspace info) with a base system-prompt template to produce the final message.
//
// # File layout
//
//	builder.go     — PromptBuilder, ContextProvider: assembles system prompts from context and configurable templates
//	tool_def.go    — ToolDefinition: represents a callable tool in the prompt sent to the LLM
package prompt
