# Review

## Files reviewed

- `internal/runtime/context_budget.go`
- `internal/runtime/conversation.go`
- `internal/runtime/conversation_test.go`
- `internal/api/client.go`
- `internal/api/client_test.go`

## Code quality findings

- Request-local projection is copy-on-write: it only allocates/copies blocks when compaction is needed and returns the original slice for small transcripts.
- Session persistence semantics are preserved: `sendStreamMessage` projects `r.session.Messages` into a provider-bound `messages` variable, but does not mutate the session.
- Existing tool-result compaction was reused for consistent markers and budgets.
- Text compaction uses the same head/tail pattern and explicit marker language, reducing ambiguity for the model.
- Token estimation now accounts for tool outputs and tool inputs, improving emergency/preflight compaction decisions.

## Residual risks

- The default text budget is heuristic (`16k` tokens per large text block). Future model-aware budgets could tune this by provider/model capability.
- Request-local compaction can omit relevant middle content from very large historical text blocks. Markers instruct the model to ask/rerun narrower lookup if needed.
- Existing workspace has unrelated modified files; review was limited to affected context-management changes.

## Verdict

Approved for targeted improvement. The change is small, reversible, tested, and aligned with reducing repeated provider-token waste.
