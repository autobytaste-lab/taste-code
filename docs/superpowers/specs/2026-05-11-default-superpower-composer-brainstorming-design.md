# Default Superpower Composer Input to Brainstorming

Date: 2026-05-11

## Context

TasteCode has Superpower mode in both Flutter clients. When users type plain text into the composer while Superpower mode is active, the input is currently transformed by `superpowerModePromptForInput(...)` into:

```text
/superpower run using-superpowers "<typed text>"
```

The explicit Superpower workflow buttons already use the `brainstorming` skill for starting design work. The requested change is to make plain Superpower-mode composer input use `brainstorming` by default as well.

## Goal

When Superpower mode is active and a user submits plain text, TasteCode should inject:

```text
/superpower run brainstorming "<typed text>"
```

Explicit `/superpower ...` or `/superpowers ...` slash commands must continue to pass through unchanged.

## Recommended Approach

Use the minimal helper change:

- Update `superpowerModePromptForInput(...)` to call `superpowerRunPrompt('brainstorming', trimmed)` for non-empty plain text.
- Keep `isSuperpowerSlashPrompt(...)` behavior unchanged.
- Keep `superpowerRunPrompt(...)` fallback behavior unchanged, so direct calls with an empty skill still normalize to `using-superpowers`.
- Keep composer display text as `superpower: "<typed text>"`; it describes the mode rather than the injected skill and avoids UI churn.

This approach is small, explicit, and aligned with the existing Start Brainstorming flows.

## Files and Components

### Desktop Flutter client

- `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Owns `superpowerModePromptForInput(...)`.
- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Contains or can contain helper-level expectations for Superpower prompt injection.

### iOS Flutter client

- `clients/flutter/tastecode_ios/lib/main.dart`
  - Owns the equivalent Superpower prompt helpers in the iOS target.
- `clients/flutter/tastecode_ios/test/widget_test.dart`
  - Contains or can contain matching helper-level expectations.

## Data Flow

1. User switches composer UI mode to Superpower.
2. User submits plain text, for example `Build a settings screen`.
3. Submit handling calls `superpowerModePromptForInput(...)`.
4. The helper detects this is not already a Superpower slash command.
5. The helper returns `/superpower run brainstorming "Build a settings screen"`.
6. Existing submit flow sends that prompt to the runtime and displays the normal Superpower-mode display text.

## Error Handling and Edge Cases

- Empty input remains empty.
- Explicit `/superpower` and `/superpowers` prompts remain unchanged.
- Quotes and backslashes in typed input continue to be escaped by `superpowerRunPrompt(...)` via the existing quote escaping helper.
- Attachments remain handled by the existing `composePromptWithAttachments(...)` flow after mode prompt conversion.

## Testing

Add or update tests in both Flutter clients to verify:

- `superpowerModePromptForInput('Make a plan')` returns `/superpower run brainstorming "Make a plan"`.
- Existing `/superpower ...` slash commands pass through unchanged.
- Existing escaping behavior remains intact for quoted plain text.

## Out of Scope

- Adding user settings for selecting a default Superpower skill.
- Changing Superpower panel workflow buttons.
- Changing runtime Superpower API defaults.
- Changing visible composer labels beyond existing tests if no behavior requires it.
