# Final Turn Summary Compact Blurry Reveal Design

## Context

TasteCode's Flutter conversation UI already uses motion in several places:

- `_TurnActivitySummary` renders compact tool/change summaries in `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`.
- `TurnActivitySummaryDisplay` is built from runtime tools and optional turn summaries in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`.
- `AssistantBlurryReveal` renders assistant text with a blur, opacity, and slight vertical settle in `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`.
- Running tools already use `_RunningToolRevealText`, while completed summaries currently render their final collapsed label directly.

The desired improvement is a smoother first appearance for the completed/final turn summary. The effect should feel related to the assistant reveal but be lighter and faster because the summary row is compact.

## Goal

When a completed turn summary first appears, reveal it with a lightweight blurry entrance instead of letting it appear abruptly.

The feature is intentionally scoped to completed/final summaries only. It should not animate running label changes, expansion/collapse details, or normal assistant final text.

## Non-goals

- No runtime, backend, or data-model changes.
- No changes to how turn summaries are parsed or generated.
- No animation for running summary label updates.
- No redesign of tool rows, expanded details, undo/redo controls, or assistant text rendering.
- No golden-test requirement unless later requested.

## Recommended approach

Add a small isolated Flutter motion wrapper, conceptually named `CompactSummaryBlurryReveal`, and use it around the completed `_TurnActivitySummary` compact content.

This is preferred over directly reusing `AssistantBlurryReveal` because assistant text reveal is tuned for larger text blocks. A dedicated compact wrapper keeps the new timing independent, avoids changing existing assistant reveal behavior, and localizes the risk to final summary rendering.

## Architecture

The existing data/rendering path remains unchanged:

```text
RuntimeTool / TurnToolSummary
  -> buildTurnActivitySummaryDisplay(...)
  -> TurnActivitySummaryDisplay
  -> _TurnActivitySummary
```

The only change happens at render time in `_TurnActivitySummary`: when the widget is showing a non-running completed summary, wrap the compact visible summary content in the new reveal wrapper.

Running tool loops continue to use `_RunningToolRevealText`. Assistant final text continues to use `AssistantBlurryReveal`. Expanded details remain outside the completed-summary reveal so user-driven expansion does not blur or reanimate detail rows.

The wrapper can live near existing conversation motion primitives, preferably in `conversation_motion.dart`, or near `_TurnActivitySummary` if that keeps the dependency simpler. It should be test-visible enough to assert that completed summaries use it and running summaries do not.

## Component behavior

`CompactSummaryBlurryReveal` should take:

- `child`: the compact summary content to reveal.
- `revealKey`: a stable identity for when the reveal should restart.
- Optional `enabled`: useful for bypassing animation in edge cases or tests if needed.

The motion profile should be lighter than `AssistantBlurryReveal`:

- Duration: about 220-280ms.
- Max blur: about 0.6-1.0px.
- Initial opacity: about 0.82-0.90.
- Vertical translate: about 1-2px.
- Easing: existing Flutter ease-out curves such as `Curves.easeOutCubic` and `Curves.easeOutQuart`.

The animation starts when the completed summary first appears or when its stable reveal identity changes. Once complete, it should render the plain child without a blur filter, matching the performance pattern used by `AssistantBlurryReveal`.

A suitable reveal identity can be derived from stable visible summary state:

- `display.collapsedLabel`
- `display.toolCount`
- `display.changedFileCount`
- `display.added`
- `display.removed`
- `display.status`

The identity should not include transient interaction state such as expansion/collapse, hover, or undo/redo busy state unless the visible summary itself changes in a meaningful way.

## Data flow and enablement rules

No new data should flow from the runtime. `_TurnActivitySummary` already has the state needed to decide whether to reveal.

Enable the compact reveal when all are true:

- `display.hasActivity` is true.
- `display.status` is not `TurnActivityStatus.running`.
- The effective `toolLoopActive` value is false.
- The compact completed summary is actually being rendered.

Do not apply the compact reveal when:

- tools are still running;
- the collapsed label changes while the turn is running;
- the user expands or collapses details;
- assistant text is rendered as a normal final answer outside the summary;
- existing completed assistant turns suppress the summary because clear final text is visible.

## Edge cases and constraints

The implementation must preserve existing behavior covered by `completed_tool_turn_summary_display_test.dart`:

- Completed assistant tool turns with final text continue to hide stale activity summaries and raw tool output.
- File-only completed summaries still show file counts, line totals, and undo/redo controls.
- Light mode continues to hide explicit status words such as `success` and `failed` in compact summary display.
- Tool details expansion still requires explicit user interaction before raw output is visible.

For accessibility and performance:

- Keep blur small and short-lived.
- Avoid repeated blur during list rebuilds by using a stable reveal key.
- Settle to an unfiltered child after animation completion.
- Do not animate expanded details after user interaction.

## Testing plan

Add focused Flutter widget tests rather than broad golden tests.

1. **Completed file-only summary starts blurred and settles sharp**
   - Build a completed summary through `TurnActivitySummaryTestHarness`.
   - Assert that the compact reveal wrapper is present.
   - Assert initial opacity is below 1 and/or an `ImageFiltered` blur is present.
   - Pump past the compact settle duration.
   - Assert opacity is 1 and blur has been removed or reduced to the plain child path.

2. **Running summary does not use completed-summary reveal**
   - Build a running tool summary.
   - Assert it does not use the compact completed-summary reveal wrapper.
   - Existing running reveal behavior remains intact.

3. **Expansion does not restart or reapply blur**
   - Build a completed summary with expandable details.
   - Pump until the reveal settles.
   - Tap to expand details.
   - Assert details appear and the compact reveal does not reset to initial opacity.

4. **Existing completed-turn behavior remains unchanged**
   - Keep the current completed-tool-turn summary tests passing.
   - Extend them only where necessary to assert the new wrapper appears for file-only completed summaries and does not appear when the summary is intentionally suppressed.

## Acceptance criteria

- Completed/final compact turn summaries reveal with a lightweight blur/opacity/settle effect.
- The effect is visibly lighter and faster than assistant text reveal.
- Running tool summaries do not get the completed-summary reveal.
- Expansion/collapse does not restart the reveal.
- Existing completed-turn and raw-output hiding behavior remains unchanged.
- New widget tests cover completed reveal, running exclusion, and expansion stability.
