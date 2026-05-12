# Assistant Blurry Text Reveal Design

Date: 2026-05-12

## Context

The Flutter conversation UI currently buffers assistant stream text and flushes it into the active chat on a timed cadence. Assistant text is then rendered by the conversation markdown components. While a turn is live, the renderer splits text into section-like blocks and each new section can animate with opacity, upward translation, and blur. When the turn completes, the same message is rendered as selectable markdown.

The desired UX is a stronger, more intentional **Blurry Text Reveal** for assistant text. The effect should apply to both live streaming assistant responses and completed assistant messages. During streaming, the visible assistant message should subtly re-reveal as a whole rather than only revealing the newest paragraph or text fragment.

## Goals

- Display assistant text with a blur-to-sharp reveal animation.
- Apply the reveal during live streaming and once again when the response becomes final/completed.
- Re-reveal the whole visible assistant text body on streaming updates for a cinematic feel.
- Adapt effect strength so short messages feel more cinematic while long or fast-streaming responses remain readable and performant.
- Keep runtime events, chat models, tool rows, ask prompts, and stream buffering unchanged.
- Avoid stacked/double blur animations that make the UI jittery.

## Non-goals

- No backend/runtime protocol changes.
- No redesign of tool rows, ask prompts, activity summaries, workforce blocks, or artifact previews.
- No change to assistant markdown semantics, link handling, image preview behavior, or final selectable markdown behavior.
- No accessibility reduced-motion override for this feature; the reveal should always run as requested.

## Recommended approach

Use a reusable message-level Blurry Text Reveal wrapper around assistant text rendering.

The stream data flow stays unchanged:

1. Runtime sends assistant text deltas.
2. `_queueAssistantText` buffers text.
3. `_flushPendingAssistantText` appends buffered text to the active assistant message.
4. `_notifyActiveConversationChanged` causes the conversation UI to rebuild.
5. `_AssistantTextBlock` renders streaming/final markdown or plain text.
6. A new assistant reveal wrapper animates the rendered assistant body from blurred/soft to sharp.

This keeps animation concerns local to the conversation UI renderer and avoids coupling animation behavior to runtime events or chat state mutation.

## Components

### Assistant reveal wrapper

Add a focused widget, named along the lines of `_AssistantBlurryReveal`, in the conversation markdown/rendering area.

Responsibilities:

- Wrap the assistant text body widget.
- Animate blur, opacity, and optional slight vertical translation from soft to sharp.
- Restart the reveal when its reveal generation/key changes.
- Use adaptive animation settings based on text length and streaming/final state.
- Keep layout stable by avoiding padding/size changes.
- Dispose animation controllers and timers safely.

Suggested inputs:

- `child`: the already-rendered assistant text body.
- `textLength`: current assistant text length.
- `isStreaming`: true while the assistant turn is live.
- `revealKey` or `generation`: value that changes when a re-reveal should occur.

### Adaptive reveal profile

Add a small helper to select animation settings.

Behavior:

- Short messages: stronger blur, slightly longer duration, more cinematic feel.
- Medium messages: moderate blur and duration.
- Long messages: lower blur and shorter duration.
- Very large/code-heavy responses: minimal blur and short duration to reduce frame-drop risk.

The profile should cap blur strength and duration. It should keep the effect present for all assistant text while making the cost smaller as content grows.

### Existing assistant text renderers

`_AssistantTextBlock` should remain responsible for choosing among:

- final/selectable markdown,
- streaming markdown,
- streaming plain text.

After choosing the body, it should wrap that body in the assistant reveal wrapper. The existing section-level streaming reveal should be removed, disabled, or reduced for assistant text so the message-level reveal is the primary animation and effects do not stack.

## Reveal triggering

Streaming behavior:

- Each rendered assistant text update can trigger a whole-body re-reveal.
- Since stream text is already flushed on a timed cadence, the reveal can use the rendered-update cadence rather than per-character animation.
- As text grows, adaptive settings make repeated reveals lighter and quicker.

Final behavior:

- When `turnDone` changes to true and rendering switches to final/selectable markdown, perform one final blur-to-sharp reveal.
- Completed messages should not repeatedly reanimate on unrelated rebuilds.

Replacement behavior:

- If assistant text shrinks or is replaced instead of appended, treat it as a new reveal generation.

## Performance and safeguards

- Use paint-only animation properties where possible: blur, opacity, and very small translation.
- Avoid repeated layout changes during reveal.
- Keep blur capped, especially for long markdown, code blocks, and very large responses.
- Avoid running both the old section-level blur reveal and the new message-level reveal on the same assistant text.
- Keep tool rows, ask prompts, activity summaries, artifact previews, and workforce blocks outside the reveal so functional UI remains stable and readable.
- Empty assistant text should render nothing and should not start an animation.

## Error handling

No new runtime error paths are expected. The feature is purely presentational.

- If animation state is disposed while a turn continues streaming, the widget should stop cleanly without affecting the stream.
- If text is empty, render no reveal wrapper.
- If text changes unexpectedly, restart with a new reveal generation.
- If content is extremely large, keep the reveal minimal rather than disabling it entirely.

## Testing and acceptance criteria

### Behavior tests

- Streaming plain assistant text is displayed through the blurry reveal wrapper.
- Streaming markdown assistant text is displayed through the blurry reveal wrapper.
- Completed/selectable assistant markdown receives a final blur-to-sharp reveal.
- Tool rows, ask prompts, activity summaries, workforce blocks, and artifact previews are not included in the assistant text reveal.
- Rebuilds that do not change assistant text do not restart completed-message animations.
- Text replacement or shrink starts a new reveal generation.

### Visual acceptance

- Assistant text visibly transitions from blurry/soft to sharp.
- Short messages feel cinematic.
- Long messages remain readable and responsive because the effect becomes lighter.
- During streaming, the whole visible assistant message subtly re-reveals.
- The final completed response gets a polished blur-to-sharp finish.
- Current scroll-to-bottom behavior remains stable.

### Performance acceptance

- No obvious frame drops on long streaming responses.
- Blur strength is capped for large responses.
- Old section-level blur does not stack with the new message-level blur.
- Existing stream/build/scroll diagnostics remain useful for checking rebuild behavior.
