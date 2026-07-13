// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package tools implements the concrete tool handlers that the LLM can invoke
// during a conversation turn. Each handler receives JSON input, performs its
// operation (file I/O, shell execution, web fetch, agent spawning, etc.), and
// returns structured output as a JSON string.
//
// # File layout
//
//	agent.go             — AgentInput/AgentOutput: spawns sub-agents with manifest tracking and status polling
//	bash.go              — BashCommandInput/BashCommandOutput: executes shell commands until exit or parent cancellation, with background mode and sandbox flags
//	bash_validation.go   — PermissionMode / ValidationResult: validates bash commands against active permission policy (allow/block/warn)
//	file_ops.go          — FileOps: read_file, write_file, edit_file, glob_search, grep_search with size caps and path safety
//	lsp.go               — LSPClient: dispatches requests to a language server for symbols/references/diagnostics/hover/definition
//	notebook_edit.go     — NotebookEditInput/NotebookEditOutput: Jupyter .ipynb cell manipulation (replace/insert/delete)
//	pdf_extract.go       — ExtractText / LooksLikePDFPath: extracts readable text from PDF files by parsing stream objects
//	sandbox.go           — FilesystemIsolationMode: controls filesystem access restrictions inside sandboxes
//	skill.go             — SkillInput/SkillOutput, ExecuteSkill: loads project/user skills through shared resolver
//	task_manager.go      — TaskPacket / TaskStatus enums: creates, tracks, and persists structured background tasks
//	web_fetch.go         — FetchURL: fetches a URL and strips HTML to return plain text content
package tools
