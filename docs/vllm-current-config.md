# vLLM Configuration — Current State

**Last updated**: 2026-07-29  
**Branch**: `refactor/flutter-components-by-domain`

---

## Table of Contents
1. [Overview](#overview)
2. [Remote vLLM Server](#remote-vllm-server)
3. [TasteCode Workspace Configuration](#tastecode-workspace-configuration)
4. [Go-Side vLLM Integration](#go-side-vllm-integration)
5. [Flutter Client Integration](#flutter-client-integration)
6. [vLLM CLI Startup Flags](#vllm-cli-startup-flags)
7. [Anti-Loop & Safety Defaults](#anti-loop-&-safety-defaults)
8. [Operational Notes & Best Practices](#operational-notes-&-best-practices)
9. [Health Checks & Diagnostics](#health-checks-&-diagnostics)
10. [Known Limitations & Fallbacks](#known-limitations-&-fallbacks)
---

## Overview

TasteCode connects to a **remote vLLM server** running **NVIDIA Qwen3.6 35B A3B NVFP4** (also documented for a 27B variant). The workspace uses vLLM as the **default provider** for all agent turns, with OpenAI-compatible `chat_completions` API semantics and Qwen3-specific XML tool-call parsing.

Key identifiers:

| Property | Value |
|----------|-------|
| Default provider | `vllm` |
| Endpoint URL | `http://192.168.100.103:8000/v1` |
| Served model name | `Qwen3.6-35B-A3B-NVFP4` (remote), `Qwen3.6-27B-NVFP4` (alternate docs) |
| Hugging Face root | `nvidia/Qwen3.6-35B-A3B-NVFP4` / `nvidia/Qwen3.6-27B-NVFP4` |
| OpenAI API mode | `chat_completions` |
| Auth mode | `none` (no API key required) |
| Tool call parser | `qwen3_xml` |
---

## Remote vLLM Server

### Machine Details

- **Host**: `dev@192.168.100.103` (Tailscale network, bound to `0.0.0.0:8000`)
- **Python venv**: `/home/dev/.venvs/vllm/bin/vllm`
- **Systemd user service**: `~/.config/systemd/user/vllm-qwen36-nvfp4.service`
### Helper Commands on Remote Server

```bash
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 status'    # Service status + PID + uptime
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 health'    # HTTP health check endpoint  
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 models'    # Model listing via /v/models endpoint  
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 logs'      # Tail the vLLM server log output  
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 restart'   # Restart the systemd service  
```
### Model Advertisement (from `/v1/models`)

The remote server advertises its model at the `/v1/models` endpoint.

```jsonc
{
  "data": [ {
    "id": "Qwen3.6-35B-A3B-NVFP4",
    "object": "model",
    "owned_by": "vllm",
    "max_model_len": 262144
  }],
  ...
}
```
### Direct Health Checks

Manual health checks can be performed from any machine with network access:

```bash
curl -fsS http://192.168.100.103:8000/health
curl -fsS http://192.168.100.103:8000/v1/models | python3 -m json.tool
```
---

## TasteCode Workspace Configuration

The workspace configuration lives in `.tastecode/settings.json`. Below are the relevant sections extracted and annotated:
### Provider Configuration (`providers.vllm`)

```jsonc
{
  "providers": {
    "vllm": {
      "type": "vllm",
      "label": "vLLM Qwen3.6 35B A3B NVFP4",
      "baseURL": "http://192.168.100.103:8000/v1",
      "auth": "none",
      "openAIAPI": "chat_completions",
      "toolCallParser": "qwen3_xml",
      "chatTemplateKwargs": {
        "enable_thinking": false
      },
      "conversationDisplay": "codex",
      "enabled": true,
      "local": true
    }    }
  }
}
```

### Model Entry (`models.vllm_qwen3_6_35b_a3b_nvfp4`)

```jsonc
{
  "models": {
    "vllm_qwen3_6_35b_a3b_nvfp4": {
      "contextWindow": 131072,
      "compactContextWindow": 65536,
      "maxOutputTokens": 8192,
      "enabled": true,
      "label": "vLLM Qwen3.6 35B A3B NVFP4",
      "model": "nvidia/Qwen3.6-35B-A3B-NVFP4",
      "provider": "vllm"    }
  }
}
```

### Default Selection

```jsonc
{
  "defaultProvider": "vllm",
  "model": "nvidia/Qwen3.6-35B-A3B-NVFP4"}
```

This makes vLLM the default provider and selects the specific model entry above when no explicit model override is provided during turn execution.
---

## Go-Side vLLM Integration

The Go backend provides two parallel streaming paths for vLLM: an OpenAI-compatible adapter and a goai-backed path that uses the `github.com/zendev-sh/goai/provider/vllm` library for native structured chunk handling when supported.
### Default Config Constants (`go/internal/api/vllm.go`)

```go
// From OpenAiCompatConfigVLLM():
OpenAiCompatConfig{
    ProviderName:            "vLLM",
    APIKeyEnvironment:       "VLLM_API_KEY",
    BaseURLEnv:              "VLLM_BASE_URL",
    DefaultBaseURL:          "http://127.0.0.1:8000/v1",
    MaxRequestBodyBytes:     OpenAIMaxRequestBodyBytes,
    EnableThinking:          true,
    IncludeUsageInStreaming: true,
}