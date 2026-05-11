# Plan

Run: improve-1777914060124
Objective seed: allow user paste image from clipboard to input line REPL for handle image + text prompt

## Selected Objective

Complete and harden the REPL image-prompt path so a user can include an image reference alongside text in the Bubble Tea REPL input, see a clear attachment preview in the transcript, and have the submitted prompt carry image context without breaking normal text prompts, slash commands, copy commands, or queued submissions.

## Evidence And Current State

- The active improvement session is recorded in `IMPROVEMENT.md` with the image-plus-text prompt objective.
- `EXECUTION.md` shows an initial implementation already exists:
  - `prepareBubblePromptWithImageMarkers`
  - `extractBubbleImageMarkers`
  - submit/display integration in `go/internal/tui/bubble_repl.go`
  - tests in `go/internal/tui/bubble_repl_test.go`
  - `go test ./...` previously passed after related fixes
- Current parser behavior in `go/internal/tui/bubble_repl.go` recognizes tokenized image markers:
  - `@image:/path/to/file.png`
  - `@image=/path/to/file.png`
- Current display behavior appends a transcript line like `📎 image: /path/to/file.png` while the submitted text appends `Attached image: /path/to/file.png`.
- The API layer already contains multimodal attachment conversion in `go/internal/api/multimodal.go`, but this plan should avoid broad API changes unless the REPL submit path demonstrably supports structured `types.ContentBlock` attachments.

## Scope

### In Scope

1. Verify the current marker-based implementation compiles and tests pass.
2. Confirm prompt preparation preserves normal text input exactly enough for existing behavior.
3. Add or refine tests for:
   - text-only prompt passthrough
   - one image marker plus text
   - multiple image markers
   - quoted image paths when supported by current parser semantics
   - image-only input fallback display
   - queued prompt display/submitted text separation
   - slash/copy/exit command behavior remains unaffected
4. Document the user-facing syntax if no real clipboard-image extraction is implemented in this session.
5. Record QA and review evidence in this improvement directory.

### Out Of Scope

- Native OS clipboard image extraction if the current runtime does not already expose it safely.
- Provider-specific multimodal request rewiring unless a small, already-supported attachment path is available.
- Binary image storage, image upload service, OCR, or screenshot tooling changes.
- Large refactors of the REPL model, provider routing, or API client architecture.

## Implementation Checklist

- [ ] Re-read `go/internal/tui/bubble_repl.go` around submit handling and marker parsing.
- [ ] Re-read `go/internal/tui/bubble_repl_test.go` to identify existing coverage and gaps.
- [ ] Run targeted tests:
  - `cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tui`
- [ ] If tests fail, fix only the REPL image-marker path or update stale tests caused by the current implementation.
- [ ] Add missing focused unit tests for parser and submit/display behavior.
- [ ] Ensure `prepareBubblePromptWithImageMarkers` does not run command-specific side effects before exit/copy/slash command checks in a way that changes command behavior.
- [ ] Evaluate whether marker parsing should remain whitespace-token based or support quoted/spaced paths. If supporting spaced paths requires invasive parsing, document it as a follow-up instead.
- [ ] Add lightweight user-facing help or comments for image syntax if there is an existing REPL help surface nearby; otherwise defer to follow-up docs.
- [ ] Run formatting:
  - `cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/tui/bubble_repl.go internal/tui/bubble_repl_test.go`
- [ ] Run broader verification when targeted tests pass:
  - `cd /Users/dev/autobytaste/taste-code/go && go test ./...`
- [ ] Update improvement artifacts:
  - `EXECUTION.md` with files changed and commands run
  - `QA.md` with expected/actual verification results
  - `REVIEW.md` with acceptance status and risks
  - `SUMMARY.md` with final outcome and follow-ups

## Acceptance Checks

| Check | Expected Result |
| --- | --- |
| Text-only REPL input | Submitted and displayed as before, with no attachment summary. |
| `describe this @image:/tmp/example.png` | Submitted prompt includes `describe this` plus `Attached image: /tmp/example.png`; transcript shows `describe this` and an image attachment line. |
| `@image:/tmp/example.png` | Submitted prompt is a usable image-only prompt; transcript uses a clear fallback like `[image prompt]` plus attachment line. |
| Multiple image markers | All valid image paths are preserved in submitted context and display summary. |
| Slash/copy/exit commands | Existing command behavior is unchanged. |
| TUI tests | `go test ./internal/tui` passes. |
| Repo tests | `go test ./...` passes or any unrelated failure is documented with evidence. |

## Risks And Mitigations

- **Marker syntax is not true paste-from-clipboard.** Mitigate by documenting current marker-based behavior and recording native clipboard extraction as a follow-up if not implemented.
- **Paths with spaces may be broken by `strings.Fields`.** Mitigate with tests and either support quoted paths or explicitly document the limitation.
- **Submitted prompt only includes text summary, not structured image blocks.** Mitigate by checking existing submit/API capabilities before claiming full multimodal support; create a follow-up if structured attachments require deeper runtime changes.
- **Command behavior may be affected because prompt preparation happens before command dispatch.** Mitigate with command regression tests.

## Follow-Up Candidates

- Add real macOS clipboard image paste support that saves clipboard image data to a temporary workspace-safe file and inserts an `@image:` marker.
- Bridge REPL image markers into structured `types.ContentBlock` attachments so providers that support images receive binary/image data instead of only a text path summary.
- Add `/attach image <path>` or a richer attachment manager if inline marker syntax is too limited.
