# vLLM Provider Settings & Flow — TasteCode

> **Scope**: How vLLM is configured, selected, and used inside TasteCode — from JSON settings through Go backend routing, API adapters, streaming, tool-call parsing, model routing, and Flutter UI monitoring.

---

## Table of Contents

1. [Overview](#1-overview)
2. [Configuration Layers](#2-configuration-layers)
3. [Provider Endpoint Configuration](#3-provider-endpoint-configuration)
4. [vLLM Detection & Classification](#4-vllm-detection--classification)
5. [Client Initialization Flow](#5-client-initialization-flow)
6. [Request Building (OpenAI-Compatible Adapter)](#6-request-building-openai-compatible-adapter)7. [Streaming & Tool Call Parsing](#7-streaming--tool-call-parsing)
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

## 2. Configuration Layers

TasteCode configuration for providers flows through several layers:

```text
┌───────────────────┐     ┌───────────────┐     ┌──────────────┐     ┌───────────────────┐     ┌───────────────┐     ┌───────────────┐     
│   .tastecode/settings.json   │   Workspace Settings      │   │   .tastecode/settings.json.bak│   │   User Settings           │   │   Project Settings      │     
└───────────────┘           │           │           ▼           ▼         ┌─────────────────────────────┐         │   
│   RuntimeConfig (merged config consumed by runtime layers of config merging follows standard precedence: user > project > local > defaults merged into RuntimeConfig.FeatureConfig.Providers[""] = ProviderEndpointConfig{Type:"", BaseURL:"", Auth:"", OpenAIAPI:"", ToolCallParser:"", ConversationDisplay:"", Enabled:, Local:}  

RuntimeConfig.FeatureConfig.Models[""] = ModelRegistryEntryConfig{Provider:"", Model:"", Label:"", Enabled:}  

RuntimeConfig.FeatureConfig.DefaultProvider = "" (optional — if nil or empty string, Anthropic is used as default; see section 5 for resolution details.) 
```

### Configuration Precedence

TasteCode merges configuration from multiple sources in this order (later sources override earlier ones):

| Source | Location | Purpose |