# Production iPhone Public Runtime Beta Design

Date: 2026-05-09
Status: Approved design pending user spec review

## Summary

Build the first TestFlight beta of a production iPhone companion for TasteCode. The iPhone app connects to a TasteCode runtime running on the user's Mac, reachable on a public network through `./server.sh --tunnel`. The Mac remains the execution host. The iPhone is a secure remote workspace for chat, approvals, file/diff review, read-only terminal/tool output, and AutoByTaste/GSD status/actions.

This beta uses the existing Go runtime and Flutter client architecture. It does not introduce hosted cloud runtimes, account login, direct mobile editing, interactive terminal input, or a new iPhone navigation model.

## Goals

- Ship a TestFlight beta that can use TasteCode from iPhone over a public network.
- Preserve the current TasteCode layout and component model, with minimal adaptive tweaks for iPhone.
- Use pairing-code authentication for the first public-network production path.
- Keep Mac runtime startup sandbox-safe through Terminal handoff for `./server.sh --tunnel`.
- Support privacy-minimal APNs notifications through a lightweight TasteCode push relay.
- Make runtime, tunnel, pairing, stream, and notification failures understandable to beta users.

## Non-Goals

- Hosted TasteCode cloud runtime.
- TasteCode account login.
- App Store public release.
- Direct iPhone file editing.
- Interactive terminal input from iPhone.
- New iPhone navigation such as bottom tabs, a drawer, or chat-first sheets.
- Full desktop settings/provider/server-control parity on iPhone.
- Sending prompt text, file contents, diffs, terminal output, command output, or secrets to the push relay.

## Product Scope and User Flow

The first TestFlight beta is a production iPhone companion for a TasteCode runtime running on the user's Mac. The runtime is made reachable outside the local network with Cloudflare Tunnel via `./server.sh --tunnel`.

Primary flow:

1. User opens the macOS TasteCode app.
2. The macOS app shows Server Control with runtime status, tunnel/public URL status, pairing code, expiry, and a one-click Terminal handoff.
3. The Terminal handoff opens Terminal with `./server.sh --tunnel` ready to run, preserving the sandbox-safe process boundary.
4. User opens the iPhone TestFlight app.
5. User enters the pairing code.
6. iPhone calls the pairing endpoint and stores the returned bearer token and paired runtime URL.
7. iPhone connects to the public runtime URL and shows the current TasteCode workspace layout adapted for mobile.
8. User can chat with TasteCode, view streamed tool output, approve or deny prompts, browse files, review diffs, see read-only terminal/tool output, and use AutoByTaste/GSD status and safe actions.
9. When the app is backgrounded or closed, major runtime events trigger privacy-minimal APNs notifications through the TasteCode push relay.

## Architecture

The Go runtime remains the only execution engine. Flutter macOS and Flutter iOS clients communicate with the same runtime API exposed by `tastecode web`.

```text
Mac
├─ macOS Flutter app
│  └─ Server Control UI:
│     status, public URL, pairing code, Terminal handoff
├─ Terminal-launched server.sh --tunnel
│  ├─ Go TasteCode runtime: chat, tools, files, diffs, sessions, approvals
│  └─ Cloudflare Tunnel: public HTTPS/WSS URL
│
Public Network
└─ iPhone Flutter app
   └─ Connects to public runtime URL using pairing bearer token
```

A lightweight TasteCode push relay sits outside the runtime traffic path:

```text
Go runtime → TasteCode Push Relay → APNs → iPhone
```

The relay does not proxy chat, files, diffs, tools, terminal traffic, or pairing verification. It only receives minimal notification events from a paired runtime and sends APNs notifications to registered iPhones.

### Trust Boundaries

- Mac runtime owns session state, tools, permissions, files, diffs, terminal sessions, and workspace access.
- Cloudflare Tunnel publishes runtime transport to a public HTTPS/WSS URL.
- Pairing-code authentication protects iPhone runtime API requests after initial pairing.
- The macOS app does not directly spawn arbitrary runtime processes; it hands off to Terminal.
- The push relay is metadata-only and cannot inspect prompts, files, diffs, command output, terminal text, or secrets.

## iPhone UI and Feature Behavior

The iPhone beta reuses the current Flutter layout and component model. It does not add a new navigation system. The design goal is to keep TasteCode recognizable while making existing screens usable on iPhone.

Mobile behavior:

- Chat remains the central workspace.
- Existing side, review, terminal, AutoByTaste, and GSD areas stay conceptually the same.
- On narrow iPhone screens, panels may become inline expandable sections instead of side-by-side columns.
- Review/diff content is optimized for reading, not editing.
- File tree is browse/read-only.
- Terminal area is read-only and focused on runtime/tool output visibility.
- Permission prompts and `ask_user_question` prompts are easy to approve or deny from iPhone.
- Provider/model controls may remain available if already present, but the beta does not require full desktop settings parity.

| Area | First Beta Behavior |
| --- | --- |
| Chat | Full prompt submission and streaming assistant/tool events. |
| Approvals | Approve or deny permission and runtime questions. |
| Files | Browse/read-only. |
| Diffs | Review/read-only. |
| Terminal | Read-only output only. |
| AutoByTaste/GSD | Status and safe workflow actions. |
| File editing | Out of scope. |
| Terminal input | Out of scope. |
| New navigation | Out of scope. |

The minimal adaptive work targets concrete iPhone usability blockers: overflow, unreadable panel widths, inaccessible controls, keyboard safe areas, stream scrolling, touch targets, and iOS safe-area handling.

## Pairing, Public Network, and Security

The first beta uses pairing-code only authentication.

Pairing flow:

1. Mac runtime exposes `/api/pairing`.
2. macOS Server Control displays the pairing code, expiry, local/LAN URL if available, and public Cloudflare Tunnel URL if available.
3. iPhone user enters the pairing code.
4. iPhone calls `/api/pairing/verify`.
5. Runtime returns a bearer token.
6. iPhone stores the paired runtime URL and bearer token.
7. iPhone sends `Authorization: Bearer <token>` on normal runtime API requests.

Public network behavior:

- The intended public startup path is `./server.sh --tunnel`.
- The Mac app provides a one-click Terminal handoff for that command.
- The iPhone prefers the public URL when present.
- If the public URL is missing, expired, or unreachable, the app shows clear reconnect/setup guidance instead of silently failing.

Security requirements:

- Pairing codes are short-lived.
- Non-pairing public API requests require a bearer token.
- The iPhone stores the bearer token in platform storage; iOS Keychain is preferred when secure storage is added.
- The app provides a clear “forget runtime and pair again” recovery path.
- Direct file editing and terminal input remain out of scope for this beta.
- Push payloads do not include private workspace content.

## Push Notifications

The first TestFlight beta includes real APNs notifications via a lightweight TasteCode relay service.

Notification events in scope:

- Approval needed.
- Chat turn or task completed.
- Failure/error.
- Deployment live.
- Runtime disconnected.
- Tunnel/public URL expired or unavailable.

Allowed push payload data:

- Event type.
- Project/session/runtime identifiers.
- Timestamp.
- Generic message such as “Approval needed” or “Task completed”.
- Deep-link target type/id when needed.

Disallowed push payload data:

- Prompt text.
- Assistant response text.
- File content.
- Diff content.
- Terminal output.
- Command output.
- Secrets or environment values.

Relay flow:

1. iPhone registers with APNs and receives a device token.
2. iPhone sends the device token to the paired Mac runtime.
3. Mac runtime registers pairing/runtime metadata with the TasteCode push relay.
4. Runtime posts minimal event metadata to the relay when major events happen.
5. Relay sends an APNs notification to the iPhone.
6. User taps the notification.
7. iPhone opens and fetches details from the paired runtime URL using the bearer token.

Failure behavior:

- If APNs or relay registration fails, core app functionality still works.
- If the runtime cannot reach the relay, it reports degraded notification status but does not block chat.
- If notification tap occurs after tunnel expiry, the iPhone shows reconnect instructions.

## Error Handling and Recovery

User-visible error states must be explicit and actionable.

| State | User-Facing Behavior |
| --- | --- |
| Runtime offline | Show Mac setup instructions and Terminal handoff guidance. |
| Tunnel missing | Explain that public access requires `./server.sh --tunnel`. |
| Pairing code expired | Ask user to refresh or re-enter the current Mac pairing code. |
| Token rejected | Offer “Forget runtime and pair again”. |
| Public URL unreachable | Show reconnect checklist: Mac awake, runtime running, tunnel active. |
| Stream interrupted | Preserve transcript and offer reconnect/retry. |
| Push unavailable | Continue app normally; show notification setup warning. |
| Relay unreachable | Do not block runtime; show degraded notification status. |
| iOS build/signing issue | Keep TestFlight release checklist explicit. |

## TestFlight Readiness

The beta release must include:

- iOS bundle/app icon/display name review.
- App Transport Security settings compatible with HTTPS public tunnels.
- APNs entitlement and configuration.
- Privacy notes for network usage and push notifications.
- Beta onboarding text explaining the Mac runtime and public tunnel requirement.
- Diagnostics surface showing paired URL, token state, runtime health, tunnel state, and push registration status.
- Real-device verification on iPhone over LAN and public tunnel.
- Background/resume and notification-tap verification.
- Expired pairing/token scenario verification.

## Testing Strategy

Flutter tests:

- Pairing state and token persistence models.
- Connection state presentation.
- Adaptive layout decisions for narrow iPhone screens.
- Notification registration/status presentation.
- Approval prompt rendering and actions.

Go runtime tests:

- Pairing/public auth enforcement.
- Public URL/tunnel metadata exposure.
- Notification event emission for in-scope event types.
- Payload filtering to prevent private content in relay events.

Push relay tests:

- APNs request construction.
- Device registration lifecycle.
- Payload allowlist enforcement.
- Failure/retry/degraded-status behavior.

Manual TestFlight checklist:

- Pair iPhone with Mac runtime over public tunnel.
- Send a chat prompt and stream response.
- Approve a permission prompt.
- Browse files and review diffs read-only.
- Observe terminal/tool output read-only.
- Trigger each notification event type.
- Tap a notification and resume into the correct runtime state.
- Recover from tunnel expiry or runtime restart.

## Open Decisions

No open product decisions remain for this design. Implementation may still reveal engineering details, but they should preserve the approved constraints in this document.
