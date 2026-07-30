# TasteCode vLLM Qwen3.6 27B NVFP4 Integration

Date: 2026-07-29

## Summary

TasteCode has been configured and smoke-tested against a remote vLLM server running NVIDIA Qwen3.6 27B NVFP4.

- Remote host: `dev@192.168.100.103`
- vLLM endpoint: `http://192.168.100.103:8000/v1`
- Served model name: `Qwen3.6-27B-NVFP4`
- Hugging Face model root: `nvidia/Qwen3.6-27B-NVFP4`
- TasteCode provider: `vllm`
- OpenAI API mode: `chat_completions`
- Auth mode: `none`

The important compatibility setting for TasteCode is:

```json
"chatTemplateKwargs": {
  "enable_thinking": false
}
```

Without this setting, this Qwen/vLLM deployment emits its thinking trace as normal assistant text. With `enable_thinking=false`, the endpoint returns clean final-answer text suitable for TasteCode CLI, runtime, and UI output.

## Remote vLLM Service

The remote machine has a user systemd service:

```text
~/.config/systemd/user/vllm-qwen36-nvfp4.service
```

Service command reference for the currently running/tuned 27B NVFP4 deployment:

```bash
/home/dev/.venvs/vllm/bin/vllm serve nvidia/Qwen3.6-27B-NVFP4 \
  --host 0.0.0.0 \
  --port 8000 \
  --served-model-name Qwen3.6-27B-NVFP4 \
  --tensor-parallel-size 1 \
  --trust-remote-code \
  --kv-cache-dtype fp8 \
  --attention-backend flashinfer \
  --moe-backend marlin \
  --gpu-memory-utilization 0.4 \
  --max-model-len 262144 \
  --max-num-seqs 4 \
  --max-num-batched-tokens 8192 \
  --enable-chunked-prefill \
  --async-scheduling \
  --enable-prefix-caching \
  --speculative-config '{"method":"mtp","num_speculative_tokens":3,"moe_backend":"triton"}' \
  --load-format fastsafetensors \
  --reasoning-parser qwen3 \
  --tool-call-parser qwen3_xml \
  --enable-auto-tool-choice
```

This command is adapted from the NVIDIA Qwen3.6 35B A3B NVFP4 serving reference, with the model root and served model name changed to `nvidia/Qwen3.6-27B-NVFP4` / `Qwen3.6-27B-NVFP4` for the remote server at `192.168.100.103`. The endpoint remains `http://192.168.100.103:8000/v1` for OpenAI-compatible clients.

Remote helper commands are available on the server:

```bash
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 status'
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 health'
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 models'
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 logs'
ssh dev@192.168.100.103 '~/bin/vllm-qwen36 restart'
```

Manual health checks:

```bash
curl -fsS http://192.168.100.103:8000/health
curl -fsS http://192.168.100.103:8000/v1/models | python3 -m json.tool
```

Expected model listing includes:

```json
{
  "id": "Qwen3.6-27B-NVFP4",
  "root": "nvidia/Qwen3.6-27B-NVFP4",
  "owned_by": "vllm",
  "max_model_len": 262144
}
```

## TasteCode Workspace Configuration

This workspace's `.tastecode/settings.json` selects the remote vLLM provider by default:

```json
{
  "defaultProvider": "vllm",
  "model": "Qwen3.6-27B-NVFP4",
  "providers": {
    "vllm": {
      "type": "vllm",
      "label": "vLLM Qwen3.6 27B NVFP4",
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
    }
  },
  "models": {
    "vllm_qwen3_6_27b_nvfp4": {
      "provider": "vllm",
      "model": "Qwen3.6-27B-NVFP4",
      "label": "vLLM Qwen3.6 27B NVFP4",
      "enabled": true,
      "contextWindow": 65536,
      "compactContextWindow": 32768,
      "maxOutputTokens": 4096
    }
  }
}
```

## Direct API Verification

Clean final-answer behavior was verified with `chat_template_kwargs.enable_thinking=false`:

```bash
python3 - <<'PY'
import json, urllib.request
url = 'http://192.168.100.103:8000/v1/chat/completions'
body = {
  'model': 'Qwen3.6-27B-NVFP4',
  'messages': [
    {'role': 'user', 'content': 'Say hello in exactly 3 words. Reply with only those 3 words.'}
  ],
  'max_tokens': 80,
  'temperature': 0,
  'chat_template_kwargs': {'enable_thinking': False},
}
req = urllib.request.Request(
  url,
  data=json.dumps(body).encode(),
  headers={'Content-Type': 'application/json'},
)
with urllib.request.urlopen(req, timeout=120) as r:
  print(r.read().decode())
PY
```

Observed assistant content:

```text
Hello there friend
```

This confirms the server-side vLLM option suppresses Qwen's thinking trace for final-answer oriented TasteCode usage.

## TasteCode Integration Tests

Focused live Go integration tests passed against the remote Qwen vLLM endpoint:

```bash
cd go
VLLM_TEST_LIVE=1 \
VLLM_TEST_URL=http://192.168.100.103:8000/v1 \
VLLM_TEST_MODEL=Qwen3.6-27B-NVFP4 \
go test ./internal/api \
  -run 'TestVLLMIntegration_(SimpleStream|GoAISimpleStream|GoAISystemHistoryCompactionStream)$' \
  -count=1 \
  -v \
  -timeout 300s
```

Observed result:

```text
PASS
ok  github.com/autobytaste-lab/tastecode-go/internal/api  43.831s
```

A broader earlier focused run also passed:

```bash
cd go
VLLM_TEST_LIVE=1 \
VLLM_TEST_URL=http://192.168.100.103:8000/v1 \
VLLM_TEST_MODEL=Qwen3.6-27B-NVFP4 \
go test ./internal/api \
  -run 'TestVLLMIntegration_(SimpleStream|GoAISimpleStream|GoAISystemHistoryCompactionStream|ToolCallPromptFormat|JSONMode)$' \
  -count=1 \
  -v \
  -timeout 300s
```

Observed result:

```text
PASS
ok  github.com/autobytaste-lab/tastecode-go/internal/api  50.412s
```

Note: the `vllm-goai` tests currently log a preflight fallback:

```text
vllm-goai fallback: unsupported request feature "goai_vllm_serializes_empty_system"; using existing vLLM OpenAI-compatible adapter
```

This is expected for the current adapter. The fallback occurs before the network request and validates that TasteCode safely uses the existing OpenAI-compatible vLLM streaming path for this request shape.

## OpenAI-Compatible Client Usage

Any OpenAI-compatible client can use the endpoint with a dummy API key:

```bash
export OPENAI_BASE_URL=http://192.168.100.103:8000/v1
export OPENAI_API_KEY=not-needed
```

Example request:

```bash
curl http://192.168.100.103:8000/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "Qwen3.6-27B-NVFP4",
    "messages": [
      {"role": "user", "content": "Reply with: tastecode qwen ready"}
    ],
    "max_tokens": 64,
    "temperature": 0,
    "chat_template_kwargs": {"enable_thinking": false}
  }'
```

## Operational Notes

- Keep `openAIAPI` set to `chat_completions`; vLLM does not implement OpenAI Responses API semantics for this server.
- Keep `toolCallParser` set to `qwen3_xml` for Qwen-style XML tool-call parsing and display filtering.
- Keep `enable_thinking=false` for normal TasteCode final-answer usage. Set it to `true` only when explicitly debugging model reasoning output.
- The vLLM server advertises `max_model_len: 262144`, but this workspace's model picker entry uses a conservative `contextWindow: 65536` and `compactContextWindow: 32768` for stable agent behavior.
- The remote service is bound to `0.0.0.0:8000`. Use firewall/VPN controls if this network is not fully trusted.
