# Multi-Provider Agent Routing Migration

This checklist moves an existing single-model TasteCode workspace to named provider and model routing without breaking explicit overrides.

## 1. Preserve the Current Default

Keep the current top-level model fields. They remain the implicit `default` route and are used when routing is disabled or no routed model is configured.

```json
{
  "defaultProvider": "openai",
  "model": "gpt-4o",
  "baseURL": "https://api.openai.com/v1"
}
```

## 2. Add Named Providers

Add local and cloud endpoints under `providers`. Mark local endpoints with `"local": true` so privacy-sensitive tasks and `localFirst` policy can prefer them.

```json
{
  "providers": {
    "local-lmstudio": {
      "type": "openai-compatible",
      "baseURL": "http://127.0.0.1:1234/v1",
      "api": "responses",
      "enabled": true,
      "priority": 80,
      "local": true
    },
    "openai-chatgpt": {
      "type": "chatgpt",
      "baseURL": "https://api.openai.com/v1",
      "api": "responses",
      "auth": "oauth",
      "oauthProvider": "codex",
      "enabled": true,
      "priority": 70
    },
    "anthropic-main": {
      "type": "anthropic",
      "baseURL": "https://api.anthropic.com",
      "enabled": true,
      "priority": 60
    }
  }
}
```

For OpenAI/Codex/ChatGPT OAuth auth, login with Codex first so `~/.codex/auth.json` exists, then route models through a provider with `type: "chatgpt"` or `type: "codex"`. You can also set `oauthTokenEnv` or `oauthTokenPath` if your token is stored somewhere else. ChatGPT/Codex OAuth providers and local OpenAI-compatible base URLs default to the Responses API; set `"api": "chat_completions"` for endpoints that only support chat completions.

TasteCode can create the Codex-compatible auth file directly:

```bash
tastecode auth login
```

The command opens the OpenAI Codex OAuth URL, listens on `http://localhost:1455/auth/callback`, and falls back to pasting the redirect URL or authorization code. TasteCode reads Codex-compatible auth files from `CODEX_HOME/auth.json`, `~/.codex/auth.json`, and `~/.config/codex/auth.json`. If the saved access token is expired and a refresh token is present, TasteCode refreshes it with the Codex OAuth client and persists the rotated access/refresh token pair back into the auth file while preserving unrelated fields.

OAuth sends the access token in the same header shape as an OpenAI API key:

```bash
curl https://api.openai.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $OPENAI_AUTH_TOKEN" \
  -d '{
    "model": "gpt-5.5",
    "input": "write a haiku about ai",
    "store": true
  }'
```

## 3. Add Named Models

Register each model once with capabilities and responsibilities. Use `tool_call` for agents that can edit, run tools, or inspect files.

```json
{
  "models": {
    "local-coder": {
      "provider": "local-lmstudio",
      "model": "qwopus3.6-27b-v1-preview",
      "capabilities": ["tool_call", "reasoning", "vision"],
      "responsibilities": ["implement", "qa", "debug"],
      "quality": 8,
      "speed": 6,
      "cost": 1,
      "contextWindow": 256000,
      "maxOutputTokens": 16000,
      "enabled": true
    },
    "planner": {
      "provider": "anthropic-main",
      "model": "claude-opus-4-6",
      "capabilities": ["tool_call", "reasoning"],
      "responsibilities": ["research", "plan", "architecture", "review"],
      "quality": 10,
      "speed": 4,
      "cost": 9,
      "contextWindow": 200000,
      "maxOutputTokens": 32000,
      "enabled": true
    }
  }
}
```

## 4. Enable Routing Policy

Start with `same_responsibility_then_default` so every routed lane has a configured fallback and then the implicit default if compatible.

```json
{
  "agentModelRouting": {
    "enabled": true,
    "localFirst": true,
    "fallbackPolicy": "same_responsibility_then_default",
    "maxFallbacks": 2,
    "healthCacheTTLSeconds": 300,
    "responsibilities": {
      "implement": ["local-coder", "planner"],
      "qa": ["local-coder", "planner"],
      "debug": ["local-coder", "planner"],
      "plan": ["planner", "local-coder"],
      "architecture": ["planner", "local-coder"],
      "review": ["planner", "local-coder"],
      "summary": ["local-coder"]
    }
  }
}
```

## 5. Verify Before Long Runs

Use the route preview and health commands before launching GSD automation or teams.

```text
/models
/models health
/models route implement "fix provider streaming"
/models route review "review changed files"
```

Expected output should show the selected `model_entry_id`, provider/model, reason, privacy hint when present, and fallback chain.

## 6. Privacy Checks

Use `privacy=local_only` on agent, team, autonomous, automation, worker, or task packet calls when work contains secrets, credentials, customer data, private exports, or large proprietary snippets. The router also infers `local_only` from common sensitive markers such as `.env`, API keys, OAuth tokens, passwords, credentials, secrets, and private/customer/proprietary data.

If no local model satisfies required capabilities, routing fails closed instead of silently falling back to cloud.

## 7. Rollback

To return to old single-model behavior, set:

```json
{
  "agentModelRouting": {
    "enabled": false
  }
}
```

Explicit `model`, `provider`, and `base_url` overrides continue to work independently of routing.
