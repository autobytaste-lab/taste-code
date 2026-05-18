# TasteCode Build Gap Audit Report

Date: 2026-05-17  
Team: `tastecode-build-gap-audit` (`team_6a09f622_213`)  
Scope: Go runtime, Flutter UI, repository build/CI documentation

## Executive Summary

An agent team was created to audit why TasteCode is not fully building or passing readiness checks. The audit found that the repository is currently **not green** for the default verification path (`make check`) because both Go and Flutter checks fail.

Highest-priority blockers:

1. **Go compile failure** in `go/internal/tui/bubble_repl.go`: `undefined: utf8`.
2. **Go runtime test failures** in autonomous/team orchestration tests, especially a mismatch between planned default cowork lanes and actually launched lanes.
3. **Flutter analyzer failure** caused by 16 unused private declarations/fields.
4. **Flutter test regressions**: 30 failing tests, concentrated around assistant streaming reveal behavior, terminal panel UI, and MCP provider/plugin UI.
5. **Dependency/offline reproducibility gap**: `flutter pub get --offline` fails when `window_manager` is not already cached.

The macOS Flutter debug build succeeded in the agent audit, but CI still fails because tests/analyze run before release build checks.

## Agent Team Created

The following audit agents were launched in isolated worktrees:

| Agent | Responsibility | Status at report time | Scope |
|---|---|---:|---|
| `go-build-gap-auditor` | QA | Completed | `go/` build and tests |
| `flutter-build-gap-auditor` | QA | Completed | `clients/flutter/tastecode_ui` analyze/test/build |
| `repo-doc-gap-auditor` | Docs/CI | Still finishing when report was written | README, Makefile, CI/source-of-truth checks |

The final report also includes local verification commands run from the main worktree to fill gaps while the repo-doc agent was still finishing.

## Repository Verification Path

The root `Makefile` defines the main checks as:

```make
check: check-scripts check-go check-flutter check-landing

check-go:
	cd go && go test ./... && go vet ./...

check-flutter:
	cd clients/flutter/tastecode_ui && flutter test && flutter analyze
	cd clients/flutter/tastecode_ios && flutter test && flutter analyze

build: build-go build-flutter-macos build-flutter-ios
```

The GitHub workflow `.github/workflows/workspace-ci.yml` runs:

- `make check-scripts`
- `python .github/scripts/check_doc_source_of_truth.py`
- `make check-go`
- `make build-go`
- `make check-flutter`
- `make build-flutter-macos`
- `make check-landing`

Because `check-go` and `check-flutter` fail, the workspace CI is expected to fail before completing all build jobs.

## Go Runtime Findings

### Commands Run

Representative commands executed by the Go audit agent and local diagnostics:

```bash
cd /Users/dev/autobytaste/taste-code/go
go version
go env GOVERSION GOOS GOARCH GOMOD GOWORK
go list ./...
go build ./...
go test ./...
go test ./internal/tui ./internal/runtime ./internal/knowledgegraph
go test ./internal/runtime -run 'TestAutonomous(StartCreatesDefaultCoworkTeam|CustomLanesAndStatus)|TestConcurrentTeamCreateRoutesDeterministically' -count=1 -v
go test ./internal/tui -run 'TestBubbleREPL(SeparatesToolLoopsBetweenAssistantMessages|LiveToolBlockIsVisibleAndUpdated)' -count=1 -v
```

Observed Go version:

```text
go version go1.26.2 darwin/arm64
```

### Passing Signals

- `go list ./...` succeeds and discovers packages.
- `go/internal/knowledgegraph` passed in the selected local test run.

### Blocking Failure: TUI Compile Error

Current failure:

```text
# github.com/autobytaste-lab/tastecode-go/internal/tui
internal/tui/bubble_repl.go:2500:14: undefined: utf8
FAIL	github.com/autobytaste-lab/tastecode-go/internal/tui [build failed]
```

Likely cause:

- `bubble_repl.go` uses `utf8.DecodeRuneInString(delta)` but is missing:

```go
import "unicode/utf8"
```

Recommended fix:

1. Add `unicode/utf8` to `go/internal/tui/bubble_repl.go` imports.
2. Re-run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go build ./...
go test ./internal/tui -count=1
```

### Follow-up TUI Test Failures

Before the compile error became the active blocker, the audit observed TUI rendering test failures:

```text
--- FAIL: TestBubbleREPLSeparatesToolLoopsBetweenAssistantMessages
    tool loops should render as separate aggregate lines between assistant messages

--- FAIL: TestBubbleREPLLiveToolBlockIsVisibleAndUpdated
    tool use should keep assistant text above it
```

Likely cause:

- Recent changes around assistant continuation text and tool-loop aggregation may be merging or ordering assistant/tool display blocks incorrectly.

Recommended fix:

- After the compile error is fixed, re-run the targeted TUI tests and verify:
  - assistant text remains above live tool blocks,
  - separate tool loops render as separate aggregate lines,
  - distinct assistant/tool phases are not incorrectly merged.

### Runtime Autonomous/Team Test Failures

Observed failure:

```text
--- FAIL: TestAutonomousStartCreatesDefaultCoworkTeam
expected 5 default cowork lanes, got 1
```

The returned JSON showed:

```text
planned_agent_count: 5
task_count: 5
launched_agent_count: 1
agent_count: 1
warning: route skipped: no model candidates configured
```

Other runtime failures seen during full/selected test runs:

```text
--- FAIL: TestConcurrentTeamCreateRoutesDeterministically
TempDir RemoveAll cleanup: .../.tastecode/teams: directory not empty
```

and intermittently:

```text
--- FAIL: TestAutonomousCustomLanesAndStatus
TempDir RemoveAll cleanup: .../.tastecode/worktrees: directory not empty
```

Likely causes:

- Test assumptions expect all 5 default cowork lanes to launch immediately, but phased orchestration/routing only launched the first lane when no model candidates were configured.
- Cleanup failures suggest asynchronous team/worktree writers or background goroutines are still active when temporary directory cleanup begins.

Recommended fixes:

1. Decide whether default autonomous start should report all planned lanes or only launched lanes.
2. If tests should launch all 5 lanes, provide deterministic model routing candidates in test setup.
3. If phased launch is correct, update test expectations to distinguish `planned_agent_count` from `launched_agent_count`.
4. Add explicit shutdown/drain hooks for runtime tests that create `.tastecode/teams` or `.tastecode/worktrees`.
5. Re-run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -count=1
go test ./... -count=1
```

## Flutter UI Findings

Scope: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui`

### Commands Run

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter --version
flutter pub get --offline
flutter analyze
flutter test
flutter build macos --debug
```

Observed SDK:

```text
Flutter 3.41.9 stable
Dart 3.11.5
```

### Passing Signal

The Flutter audit agent reported:

```text
flutter build macos --debug
```

succeeded and produced:

```text
build/macos/Build/Products/Debug/tastecode_ui.app
```

### Dependency Reproducibility Gap

`flutter pub get --offline` failed:

```text
Because tastecode_ui depends on window_manager any which doesn't exist
(could not find package window_manager in cache), version solving failed.

Try again without --offline!
```

This is likely an environment/cache issue, not necessarily a `pubspec.yaml` issue.

Recommended fix:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter pub get
```

For CI/reproducibility, document that first-time setup requires network access, or provide a dependency cache strategy.

### Analyzer Failure

`flutter analyze` exits non-zero with 16 warnings. Local diagnostic output showed unused private declarations/fields including:

```text
warning • The declaration '_applyActiveAssistantTextToSummary' isn't referenced • lib/src/app/taste_code_home_turn_events.dart:134:8 • unused_element
warning • The declaration '_assistantLastCompleteSentenceEnd' isn't referenced • lib/src/components/conversation_markdown.dart:1557:5 • unused_element
warning • The declaration '_AssistantMarkdownBlockKind' isn't referenced • lib/src/components/conversation_markdown.dart:1617:6 • unused_element
```

Unused `_AssistantMarkdownBlockKind` fields:

- `none`
- `paragraph`
- `list`
- `blockquote`
- `table`
- `fence`

Unused helpers:

- `_assistantMarkdownLines`
- `_assistantFenceMarker`
- `_assistantIsHeading`
- `_assistantIsThematicBreak`
- `_assistantIsListLine`
- `_assistantIsBlockquoteLine`
- `_assistantIsTableSeparator`

Likely cause:

- Recent assistant streaming/markdown refactor orphaned helper code.

Recommended fix:

- Either remove obsolete helpers/enums or reconnect them to the assistant streaming/markdown flow.
- Re-run:

```bash
flutter analyze
```

### Flutter Test Failures

Audit agent summary:

```text
flutter test
00:09 +529 ~1 -30: Some tests failed.
```

Failure clusters:

#### Assistant streaming reveal tests

Examples:

- `assistant_blurry_reveal_test.dart`
  - `streaming assistant placeholder shows Thinking shimmer`
  - `streaming placeholder appears before first complete sentence`
  - `streaming placeholder is replaced by completed visible block`
  - `streaming placeholder follows later tool activity`
  - `first streaming sentence reveals and updates by sentence`

- `runtime_models_test.dart`
  - multiple `assistantVisibleStreamingText...` failures

Representative assertions:

```text
Expected: exactly one matching candidate
Actual: Found 0 widgets with text "Thinking"
```

```text
Expected: ''
Actual: 'Partial paragraph'
```

```text
Expected: 'First paragraph.\n\nSecond sentence is done. '
Actual:   'First paragraph.\n\nSecond sentence is done. Tail streaming'
```

Likely cause:

- Incomplete assistant prose is being revealed immediately.
- Tests expect incomplete prose, unfinished markdown blocks, and unclosed code fences to remain hidden until safe boundaries.
- The `Thinking` placeholder is absent because content is revealed instead of the placeholder being shown.

Recommended fix:

1. Review `assistantVisibleStreamingText` and related conversation markdown/rendering code.
2. Decide whether the new behavior is intended.
3. If tests are correct, restore safe-boundary reveal behavior:
   - hide incomplete prose,
   - hide unclosed fenced code blocks,
   - hide incomplete markdown/list/table/blockquote structures,
   - show `Thinking` placeholder before first safe reveal.
4. If behavior intentionally changed, update tests and remove now-unused helper code.

#### Terminal panel tests

Failed tests include:

- `terminal top bar remains the only visible terminal header`
- `read-only terminal keeps top label without action buttons`

Likely cause:

- Header/action widgets changed in a way that tests were not updated for, or duplicate terminal header/action controls are rendered.

Recommended fix:

- Verify terminal header hierarchy and read-only action button visibility.
- Update UI or tests based on intended behavior.

#### MCP provider/plugin UI tests

Failed tests include:

- `plugin MCP server card links to provider detail`
- `plugins page MCP providers tab renders provider details`
- `MCP provider tab can toggle manual providers`
- `MCP provider tab polls live status snapshots`

Likely cause:

- Provider detail navigation, labels, toggle controls, or polling status snapshots changed.

Recommended fix:

- Verify plugin/MCP providers tab behavior manually or with focused widget tests.
- Fix regressions or update tests to match intended UI.

## Repository Docs and CI Gaps

### Documentation Coverage

The README includes build/check commands such as:

```bash
make check
make build
make build-go
make build-flutter-macos
go test ./...
flutter test
```

The main CI workflow exists and covers scripts, docs source-of-truth, Go, Flutter, and landing checks.

### Gaps

1. **No single generated build-status report existed before this file**
   - Developers had to infer status by running multiple commands.

2. **Build docs do not call out current known failing areas**
   - Go TUI compile failure.
   - Runtime autonomous/team test failures.
   - Flutter analyzer/test regressions.

3. **Offline dependency behavior is not documented**
   - `flutter pub get --offline` can fail on clean machines without cached `window_manager`.

4. **CI order means build jobs may be masked by test/analyze failures**
   - This is acceptable for gating, but when debugging build readiness it is useful to run direct build commands separately:
     - `go build ./cmd/tastecode`
     - `flutter build macos --debug` or `--release`

## Recommended Fix Order

1. **Fix Go compile blocker**
   - Add missing `unicode/utf8` import in `go/internal/tui/bubble_repl.go`.

2. **Re-run Go TUI tests**
   - Address assistant/tool-loop rendering regressions if they still fail.

3. **Resolve runtime autonomous/team tests**
   - Align lane-count expectations with phased orchestration and routing behavior.
   - Fix async cleanup races in temp `.tastecode` directories.

4. **Resolve Flutter streaming reveal behavior**
   - This likely fixes the largest cluster of Flutter test failures and may reconnect/remove unused markdown helpers.

5. **Clean Flutter analyzer warnings**
   - Remove or reconnect unused private declarations.

6. **Investigate remaining Flutter UI failures**
   - Terminal panel.
   - MCP provider/plugin pages.

7. **Run full verification**

```bash
cd /Users/dev/autobytaste/taste-code
make check
make build
```

If `make build` is too broad for local macOS/iOS signing constraints, run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go build ./cmd/tastecode
go test ./...

cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter pub get
flutter analyze
flutter test
flutter build macos --debug
```

## Current Status Matrix

| Area | Command | Current status | Main blocker |
|---|---|---:|---|
| Go package discovery | `go list ./...` | Pass | None observed |
| Go build | `go build ./...` | Fail | `undefined: utf8` in `internal/tui` |
| Go tests | `go test ./...` | Fail | TUI compile/tests, runtime autonomous/team tests |
| Flutter dependency offline | `flutter pub get --offline` | Fail | `window_manager` not cached |
| Flutter analyze | `flutter analyze` | Fail | 16 unused private declarations/fields |
| Flutter tests | `flutter test` | Fail | 30 failures, mostly streaming reveal/UI tests |
| Flutter macOS debug build | `flutter build macos --debug` | Pass | None observed in agent audit |
| Repo CI | `make check` / workflow | Expected fail | Go + Flutter check failures |

## Notes

- The audit agents ran in isolated worktrees and did not intentionally modify source files.
- Local diagnostic commands were run read-only except for normal build/test cache artifacts produced by Go/Flutter tooling.
- The current main worktree already had uncommitted changes in Go TUI and Flutter UI files before this report was written.
