# Default AutoByTaste Composer Input to Brainstorming

Date: 2026-05-11

## Context

TasteCode has AutoByTaste mode in both Flutter clients. When users type plain text into the composer while AutoByTaste mode is active, the input is currently transformed by `AutoByTasteModePromptForInput(...)` into:

```text
/AutoByTaste run using-AutoByTaste "<typed text>"
```

The explicit AutoByTaste workflow buttons already use the `brainstorming` skill for starting design work. The requested change is to make plain AutoByTaste-mode composer input use `brainstorming` by default as well.

## Goal

When AutoByTaste mode is active and a user submits plain text, TasteCode should inject:

```text
/AutoByTaste run brainstorming "<typed text>"
```

Explicit `/AutoByTaste ...` or `/AutoByTaste ...` slash commands must continue to pass through unchanged.

## Recommended Approach

Use the minimal helper change:

- Update `AutoByTasteModePromptForInput(...)` to call `AutoByTasteRunPrompt('brainstorming', trimmed)` for non-empty plain text.
- Keep `isAutoByTastelashPrompt(...)` behavior unchanged.
- Keep `AutoByTasteRunPrompt(...)` fallback behavior unchanged, so direct calls with an empty skill still normalize to `using-AutoByTaste`.
- Keep composer display text as `AutoByTaste: "<typed text>"`; it describes the mode rather than the injected skill and avoids UI churn.

This approach is small, explicit, and aligned with the existing Start Brainstorming flows.

## Files and Components

### Desktop Flutter client

- `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Owns `AutoByTasteModePromptForInput(...)`.
- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Contains or can contain helper-level expectations for AutoByTaste prompt injection.

### iOS Flutter client

- `clients/flutter/tastecode_ios/lib/main.dart`
  - Owns the equivalent AutoByTaste prompt helpers in the iOS target.
- `clients/flutter/tastecode_ios/test/widget_test.dart`
  - Contains or can contain matching helper-level expectations.

## Data Flow

1. User switches composer UI mode to AutoByTaste.
2. User submits plain text, for example `Build a settings screen`.
3. Submit handling calls `AutoByTasteModePromptForInput(...)`.
4. The helper detects this is not already a AutoByTaste slash command.
5. The helper returns `/AutoByTaste run brainstorming "Build a settings screen"`.
6. Existing submit flow sends that prompt to the runtime and displays the normal AutoByTaste-mode display text.

## Error Handling and Edge Cases

- Empty input remains empty.
- Explicit `/AutoByTaste` and `/AutoByTaste` prompts remain unchanged.
- Quotes and backslashes in typed input continue to be escaped by `AutoByTasteRunPrompt(...)` via the existing quote escaping helper.
- Attachments remain handled by the existing `composePromptWithAttachments(...)` flow after mode prompt conversion.

## Testing

Add or update tests in both Flutter clients to verify:

- `AutoByTasteModePromptForInput('Make a plan')` returns `/AutoByTaste run brainstorming "Make a plan"`.
- Existing `/AutoByTaste ...` slash commands pass through unchanged.
- Existing escaping behavior remains intact for quoted plain text.

## Out of Scope

- Adding user settings for selecting a default AutoByTaste skill.
- Changing AutoByTaste panel workflow buttons.
- Changing runtime AutoByTaste API defaults.
- Changing visible composer labels beyond existing tests if no behavior requires it.
