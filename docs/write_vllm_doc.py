#!/usr/bin/env python3
"""Generate the vLLM Provider Settings & Flow documentation."""

doc = r"""# vLLM Provider Settings & Flow — TasteCode

> **Scope**: How vLLM is configured, selected, and used inside TasteCode — from JSON settings through Go backend routing, API adapters, streaming, tool-call parsing, model routing, and Flutter UI monitoring.

---

## Table of Contents

1. [Overview](#1-overview)
2. [Configuration Layers](#2-configuration-layers)
3. [Provider Endpoint Configuration](#3-provider-endpoint-configuration)
4. [vLLM Detection & Classification](#4-vllm-detection--classification)
5. [Client Initialization Flow](#5-client-initialization-flow)
6. [Request Building (OpenAI-Compatible Adapter)](#6-request-building-openai-compatible-adapter)
7. [Streaming & Tool Call Parsing](#7-streaming--tool-call-parsing)
8. [goai vLLM Adapter (Structured Tool Calls)](#8-goai-vllm-adapter-structured-tool-calls)
9. [vLLM Anti-Loop Defaults](#9-vllm-anti-loop-defaults)
10. [Thinking / Reasoning Support (`enable_thinking`)](#10-thinking--reasoning-support-enable_thinking)
11. [Chat Template Kwargs](#11-chat-template-kwargs)
12. [Model Routing Integration](#12-model-routing-integration)
13. [vLLM Host Metrics Monitoring](#13-vllm-host-metrics-monitoring)
14. [Flutter UI — vLLM Monitor Panel](#14-flutter-ui--vllm-monitor-panel)
15. [Conversation Display Modes](#15-conversation-display-modes)
16. [Environment Variables](#16-environment-variables)
17. [Full Settings JSON Example (vLLM Section)](#17-full-settings-json-example-vllm-section)
18. [Reference Files & Entry Points](#18-reference-files--entry-points)

---

## 1. Overview

TasteCode treats **vLLM** as a self-hosted / local OpenAI-compatible inference server that speaks the OpenAI `/v1/chat/completions` API natively but with several important differences:

| Aspect | OpenAI Cloud | vLLM (via TasteCode) |
|--------|-------------|----------------------|
| API endpoint | `/v1/chat/completions` or `/v1/responses` | `/v1/chat/completions` only |
| Tool call format | Structured `tool_calls` array in response chunks | Qwen-style XML (`<tool_call>`) by default; structured via goai library |
| Thinking/reasoning | Via `reasoning_effort` parameter (OpenAI Responses API) | Via `enable_thinking` top-level key or `chat_template_kwargs.enable_thinking` |
| Anti-loop defaults | Not needed (cloud-controlled generation length) | Conservative temperature/frequency/presence penalties applied automatically |

### Key Design Decisions

- **Provider classification**: vLLM is classified as `ProviderOpenAI` because it uses the OpenAI-compatible chat completions API wire format. The actual provider name used in config is `"vllm"`.

- **Tool call parsing**: By default, TasteCode assumes vLLM models use the **Qwen3 XML** tool call parser (`qwen3_xml`). This means tool calls appear as `<tool_call function="...">...</tool_call>` XML blocks embedded in the assistant's text stream rather than structured JSON tool call objects in a separate `tool_calls` array field on each stream chunk. The streaming path filters raw XML markup from the chat display while still accumulating full text for tool call extraction via regex/parse logic in `maybeExtractToolCallsFromText()`.

- **Two streaming paths**: TasteCode supports two distinct streaming implementations for vLLM:

  1. **OpenAI-Compatible Path** (`streamOpenAICompatibleFallback`): The original path that sends requests to `/v1/chat/completions`, parses SSE chunks from the raw HTTP response, extracts text deltas and text-embedded tool calls using the configured parser kind (default: `qwen3_xml`). This path handles most local vLLM deployments where tools are embedded in text output rather than returned as structured delta chunks by the server-side implementation of goai/vllm library integration with structured tool call chunks from the goai/vllm library's native chunk types (`ChunkToolCallStreamStart`, `ChunkToolCallDelta`, `ChunkToolCall`). If no structured tool calls were emitted by goai, it falls back to extracting them from accumulated text/reasoning content using the same `maybeExtractToolCallsFromText()` logic used by the OpenAI-compatible path (deduplication via emitted set).

  2. **goai Path** (`streamGoAIVLLMOrFallback`): Uses the external [`goai`](https://github.com/zendev-sh/goai/tree/main/provider/vllm/provider/vllm package for native structured tool call chunks when available, with fallback to OpenAI-compatible path if unsupported features are detected (e.g., responses API mode). This path is selected when the provider type is `"vllm-goai"` or `"goai-vllm"`. If no structured tool calls were emitted by goai, it falls back to extracting them from accumulated text/reasoning content using the same `maybeExtractToolCallsFromText()` logic used by the OpenAI-compatible path (deduplication via emitted set).

---

## 2. Configuration Layers

TasteCode configuration for providers flows through several layers:

```text
┌───────────────────┐     ┌───────────────┐     ┌──────────────┐     ┌───────────────────┐     ┌───────────────┐     ┌───────────────┐     ┌───────────────┐     
│   .tastecode/settings.json   │   Workspace Settings      │   │   .tastecode/settings.json.bak│   │   User Settings           │   │   Project Settings      │     
└───────────────┘           │           │           ▼           ▼         ┌─────────────────────────────┐         │   
│   RuntimeConfig (merged config consumed by runtime layers of config merging follows standard precedence: user > project > local > defaults merged into RuntimeConfig.FeatureConfig.Providers[""] = ProviderEndpointConfig{Type:"", BaseURL:"", Auth:"", OpenAIAPI:"", ToolCallParser:"", ConversationDisplay:"", Enabled:, Local:}  

RuntimeConfig.FeatureConfig.Models[""] = ModelRegistryEntryConfig{Provider:"", Model:"", Label:"", Enabled:}  

RuntimeConfig.FeatureConfig.DefaultProvider = "" (optional — if nil or empty string, Anthropic is used as default; see section 5 for resolution details.) 
"""


with open('/Users/dev/autobytaste/taste-code/docs/vllm-provider-settings-flow.md', 'w') as f:
    f.write(doc.strip())
print("Done")
