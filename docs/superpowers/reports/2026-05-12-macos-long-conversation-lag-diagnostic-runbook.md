# macOS Long Conversation Lag Diagnostic Runbook

Date: 2026-05-12
Related design: `docs/superpowers/specs/2026-05-12-macos-long-conversation-lag-diagnostics-design.md`

## Purpose

Use this runbook to collect evidence for macOS Flutter app slowdown after 50–100 mostly plain-text chat messages. The diagnostic probe logs aggregate counts and sizes only. It does not log prompt or assistant text.

## Setup

1. Start the Flutter macOS app in debug or profile mode:

   ```bash
   cd clients/flutter/tastecode_ui
   flutter run -d macos --profile
   ```

   If profile mode is not convenient, use:

   ```bash
   cd clients/flutter/tastecode_ui
   flutter run -d macos
   ```

2. Open Flutter DevTools from the URL printed by Flutter.
3. Open the Memory and Performance views.
4. Keep the terminal visible to capture `[chat_perf]` log lines.

## Checkpoints

Capture data at these message counts:

- 0 messages
- 25 messages
- 50 messages
- 75 messages
- 100 messages

At each checkpoint record:

- DevTools memory usage
- idle frame behavior
- scroll frame behavior
- one short streaming response frame behavior
- recent `[chat_perf]` counters

## Tests

### Idle

Leave the long conversation visible with no turn running for 30 seconds. Record whether memory or frame time continues to drift.

### Scroll

Scroll from newest messages toward older messages and back. Record frame spikes and whether `[chat_perf]` message build counters rise quickly.

### Streaming

Send one short plain-text prompt. Record stream flush count, active conversation revisions, scroll requests, and frame spikes.

### Navigation

Switch away from the chat and back if history hydration is involved. Record whether memory drops, stays flat, or grows.

## Result template

```markdown
## Environment

- macOS:
- Flutter mode:
- Hardware:

## Conversation shape

| Messages | Retained text chars | Cached summaries | Hydrated details |
| --- | ---: | ---: | ---: |
| 0 | | | |
| 25 | | | |
| 50 | | | |
| 75 | | | |
| 100 | | | |

## Frame observations

| Test | Observation |
| --- | --- |
| Idle | |
| Scroll | |
| Streaming | |
| Navigation | |

## Probe counters

| Counter | Value / trend |
| --- | --- |
| homeBuilds | |
| conversationSurfaceBuilds | |
| messageBuilds | |
| activeConversationRevisions | |
| streamTextFlushes | |
| scrollToBottomRequests | |
| skippedScrollToBottomRequests | |

## Classification

- Most likely cause:
- Confidence:
- Evidence:
- Recommended next design target:
```
