# AutoByTaste Composer One-Time Brainstorming Injection Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a user selects AutoByTaste mode in the composer, the first AutoByTaste-mode submission in that chat should inject the `brainstorming` skill. After that first injection, plain chat input should stay clean and be sent as normal conversation context.

**Current issue:** `AutoByTasteModePromptForInput(...)` currently transforms every plain AutoByTaste-mode input into `/AutoByTaste run brainstorming "<typed text>"`. That is useful for the first AutoByTaste turn, but it keeps reloading the brainstorming workflow on follow-up messages instead of letting the conversation continue naturally.

**Architecture:** Treat AutoByTaste mode selection as arming a one-time bootstrap for the active chat. The existing per-chat `ChatConversation.AutoByTasteBootstrapped` flag should become the guard that decides whether plain input needs the hidden brainstorming command. The generic prompt helper should accept an explicit injection decision instead of injecting unconditionally.

**Tech Stack:** Dart, Flutter, `flutter_test`, existing TasteCode desktop Flutter client, existing TasteCode iOS Flutter legacy desktop shell.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Update AutoByTaste prompt helper behavior so it can return raw text after bootstrap.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Update `_sendCurrentInput()` and, if needed, `_setUIMode()` lifecycle behavior for one-time injection.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Replace the old "always inject brainstorming" helper test and add regression coverage for clean follow-up input.
- Modify: `clients/flutter/tastecode_ios/lib/main.dart`
  - Mirror the helper behavior in the iOS target.
- Modify: `clients/flutter/tastecode_ios/lib/src/legacy/desktop_shell.dart`
  - Mirror the one-time submit behavior in the iOS legacy desktop shell.
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart`
  - Mirror the desktop helper and submit-flow expectations.

No runtime API changes are required.

---

## Behavioral Contract

1. Selecting AutoByTaste mode opens the AutoByTaste side panel and loads project AutoByTaste state, but does not mutate the visible composer text and does not immediately send a turn.
2. If the active chat has not been bootstrapped and the user submits plain text in AutoByTaste mode, send:

```text
/AutoByTaste run brainstorming "<typed text>"
```

3. After that send is queued, mark `chat.AutoByTasteBootstrapped = true`.
4. Subsequent plain text while still in AutoByTaste mode sends exactly the trimmed user input, with no `/AutoByTaste run brainstorming` wrapper.
5. Explicit `/AutoByTaste ...` and `/AutoByTaste ...` commands always pass through unchanged and mark the chat bootstrapped so the next plain message stays clean.
6. A new chat starts with `AutoByTasteBootstrapped = false`, so the first AutoByTaste-mode message in that new chat can inject brainstorming again.
7. If project AutoByTaste state is already active, treat the active chat as effectively bootstrapped for submit purposes; follow-up messages should continue the current context rather than starting brainstorming again.

Attachment behavior:

- First AutoByTaste-mode submit with text and attachments should inject `brainstorming` around the text, then append attachments through the existing `composePromptWithAttachments(...)` flow.
- First AutoByTaste-mode submit with attachments but no text should use `/AutoByTaste run brainstorming` as the base prompt before attachments.
- After bootstrap, attachment-only and text-plus-attachment messages should use the existing clean attachment composition without the brainstorming wrapper.

Visible chat text:

- Do not expose the injected slash command as the visible user message.
- The first injected turn may keep the current AutoByTaste display tag if desired, but follow-up turns must display the user's clean typed text.

---

## Task 1: Make the AutoByTaste prompt helper state-aware

**Files:**
- `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
- `clients/flutter/tastecode_ios/lib/main.dart`

- [ ] Change `AutoByTasteModePromptForInput(...)` to accept an explicit injection flag, for example:

```dart
String AutoByTasteModePromptForInput(
  String input, {
  required bool injectBrainstorming,
}) {
  final trimmed = input.trim();
  if (isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (injectBrainstorming) {
    return AutoByTasteRunPrompt('brainstorming', trimmed);
  }
  return trimmed;
}
```

- [ ] Keep `AutoByTasteRunPrompt(...)` unchanged so its escaping and empty-context behavior stay centralized.
- [ ] Keep `isAutoByTastelashPrompt(...)` unchanged.
- [ ] Decide whether `AutoByTasteModeDisplayText(...)` needs a matching `injectedBrainstorming` flag. If follow-up messages still use this helper, update it so non-injected follow-ups display raw text.

Expected helper behavior:

```dart
AutoByTasteModePromptForInput(
  'fix login flow',
  injectBrainstorming: true,
) == '/AutoByTaste run brainstorming "fix login flow"'

AutoByTasteModePromptForInput(
  'continue with edge cases',
  injectBrainstorming: false,
) == 'continue with edge cases'

AutoByTasteModePromptForInput(
  '/AutoByTaste status',
  injectBrainstorming: true,
) == '/AutoByTaste status'
```

---

## Task 2: Gate desktop submit flow with `AutoByTasteBootstrapped`

**File:**
- `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] In `_sendCurrentInput()`, compute whether the current submission should inject brainstorming before building `rawInput`.
- [ ] The guard should require all of these:
  - `_uiMode == TasteCodeUIMode.AutoByTaste`
  - `!chat.AutoByTasteBootstrapped`
  - `!_projectAutoByTaste.active`
  - input is not an explicit AutoByTaste slash prompt
  - typed text or attachments are present
- [ ] For the first injection, use `AutoByTasteRunPrompt('brainstorming', typedInput)` directly when `typedInput` is empty but attachments are present; otherwise use the updated helper.
- [ ] For clean follow-ups, use `typedInput` as `modeInput`.
- [ ] After queuing the send, set `chat.AutoByTasteBootstrapped = true` only when:
  - this submission injected brainstorming, or
  - the submitted input is an explicit AutoByTaste slash command, or
  - project AutoByTaste state was already active.
- [ ] Do not set `AutoByTasteBootstrapped` merely because the user selected AutoByTaste mode. Selecting mode should arm the first submit, not consume it.
- [ ] Keep `_setUIMode()` focused on UI state: open the AutoByTaste tab, select it, and load project AutoByTaste state.

Suggested shape:

```dart
final AutoByTasteMode = _uiMode == TasteCodeUIMode.AutoByTaste;
final explicitAutoByTaste = isAutoByTastelashPrompt(typedInput);
final projectAlreadyActive = _projectAutoByTaste.active;
final shouldInjectBrainstorming = AutoByTasteMode &&
    !chat.AutoByTasteBootstrapped &&
    !projectAlreadyActive &&
    !explicitAutoByTaste &&
    (typedInput.isNotEmpty || attachments.isNotEmpty);

final modeInput = AutoByTasteMode
    ? shouldInjectBrainstorming
        ? AutoByTasteRunPrompt('brainstorming', typedInput)
        : AutoByTasteModePromptForInput(
            typedInput,
            injectBrainstorming: false,
          )
    : typedInput;
```

Then compose attachments with the existing `composePromptWithAttachments(modeInput, attachments)`.

---

## Task 3: Mirror iOS legacy desktop submit flow

**File:**
- `clients/flutter/tastecode_ios/lib/src/legacy/desktop_shell.dart`

- [ ] Apply the same `_sendCurrentInput()` guard and `AutoByTasteBootstrapped` updates as the desktop Flutter client.
- [ ] Keep the iOS behavior in sync with desktop for:
  - first plain AutoByTaste turn
  - follow-up plain AutoByTaste turns
  - explicit AutoByTaste slash commands
  - attachment-only first submits
  - active project AutoByTaste state

The iOS helper lives in `clients/flutter/tastecode_ios/lib/main.dart`, so update helper calls there before changing the submit flow.

---

## Task 4: Preserve lifecycle and hydration semantics

**Files:**
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ios/lib/src/data/runtime_models.dart`

- [ ] Review whether hydrated project chat history should infer `AutoByTasteBootstrapped`.
- [ ] If history includes raw AutoByTaste slash prompts or the local `AutoByTaste: "..."` display marker, set `chat.AutoByTasteBootstrapped = true` in `ProjectChatConversation.toChatConversation(...)`.
- [ ] Do not infer bootstrap from ordinary message count alone. A normal chat should still be able to select AutoByTaste mode later and get the one-time brainstorming injection.
- [ ] If no reliable historical evidence exists, leave hydrated chats unbootstrapped; project active state still prevents duplicate injection while a AutoByTaste workflow is active.

---

## Task 5: Update tests

**Desktop files:**
- `clients/flutter/tastecode_ui/test/widget_test.dart`

**iOS files:**
- `clients/flutter/tastecode_ios/test/widget_test.dart`

- [ ] Replace the existing helper test that expects every plain input to inject brainstorming.
- [ ] Add helper expectations for:
  - first plain input with `injectBrainstorming: true`
  - follow-up plain input with `injectBrainstorming: false`
  - quote and backslash escaping on the injected first turn
  - slash prompt pass-through regardless of injection flag
- [ ] Add submit-flow coverage if the existing test harness can intercept `streamTurn(...)` input:
  - select AutoByTaste mode
  - send `Build a settings screen`
  - assert the runtime payload is `/AutoByTaste run brainstorming "Build a settings screen"`
  - send `Make the empty state friendlier`
  - assert the runtime payload is `Make the empty state friendlier`
- [ ] Add or update a new-chat regression:
  - after starting a fresh chat, selecting AutoByTaste mode should arm the one-time injection again.

If widget-level submit interception is too expensive, extract a small pure helper for resolving AutoByTaste composer input and test that helper directly in both clients.

---

## Task 6: Verification

Run focused tests:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "AutoByTaste"
```

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "AutoByTaste"
```

Run broader smoke tests:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart
```

Manual verification:

1. Open a new chat.
2. Select AutoByTaste mode.
3. Submit a first plain message.
4. Confirm the runtime receives the brainstorming command but the visible chat does not show the raw slash command.
5. Submit a second plain message in the same chat.
6. Confirm the runtime receives clean plain text.
7. Start a new chat and confirm the first AutoByTaste-mode message injects brainstorming again.

---

## Out of Scope

- Changing AutoByTaste runtime command semantics.
- Changing AutoByTaste panel workflow buttons.
- Adding a user preference for default AutoByTaste skill.
- Persisting a new server-side chat metadata field unless local inference is proven insufficient.
- Reworking GSD, Transformer mode, or project AutoByTaste milestone behavior.
