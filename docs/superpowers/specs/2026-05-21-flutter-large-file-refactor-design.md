# Flutter Large File Mechanical Refactor Design

Date: 2026-05-21

## Goal

Reduce the size and improve the navigability of the largest TasteCode Flutter UI files without changing behavior. This is a behavior-preserving refactor design for:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

The work should follow the existing TasteCode Flutter patterns and prioritize low-risk mechanical extraction over deeper architecture changes.

## Scope and success criteria

This refactor is explicitly behavior-preserving. It must not change data shapes, UI behavior, styling, routing, state ownership, serialization formats, public runtime API contracts, callback semantics, labels, keys, or existing import paths.

Success means the large files become smaller entry or facade files with responsibility-focused sibling files, while existing consumers continue to import through the current public entry points:

- `data/runtime_models.dart`
- `tastecode_ui.dart`

Initial file-size goals:

- Reduce `runtime_models.dart` from about 11.4k LOC into a compatibility entry point plus domain files, aiming for extracted files that are generally under 1.5k-2k LOC where practical.
- Keep `review_panel.dart` focused on `_ReviewPanel` orchestration and move independent right-panel feature widgets into focused part files.
- Keep `composer.dart` focused on `_Composer` orchestration and move independent composer feature widgets into focused part files.

## Recommended approach

Use a mechanical extraction approach based on existing library boundaries.

Rejected alternatives:

1. Creating new domain libraries with explicit imports and exports everywhere would create cleaner long-term boundaries, but it is higher risk because many symbols are private and the UI already uses a shared `part` library pattern.
2. Refactoring only the UI files would reduce visible component LOC faster, but it would leave the largest file, `runtime_models.dart`, untouched.

The recommended staging is:

1. Split `runtime_models.dart` by domain while preserving the public entry point.
2. Split `review_panel.dart` into focused UI part files.
3. Split `composer.dart` into focused UI part files.

Each stage should be independently buildable and committed in small domain-scoped steps.

## Architecture and file boundaries

### Data and API models

Keep `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` as the compatibility entry point. Move declarations into domain-focused files only when existing imports through `runtime_models.dart` can continue working.

The implementation plan should choose the lowest-risk Dart mechanism after checking privacy and import constraints. If private declarations or extension visibility make normal imports risky, use a `part` structure for the split. If a declaration can safely live in a normal sibling library and remain exported through `runtime_models.dart`, use explicit imports/exports.

Intended grouping:

- Chat, conversations, conversation elements, attachments, and queued input.
- Runtime API client, auth client wrapper, API errors, and API exceptions.
- Workspace, auth, settings, monitor settings, session persistence, and Tailscale models.
- Providers, AutoByTaste, skills, MCP, plugin marketplace, and plugin UI manifest models.
- Git review, diffs, branches, review comments, and status helpers.
- Runtime events, UI errors, tools, terminal sessions, logs, asks, context, compaction, and submit results.
- Workforce, teams, agents, orchestration, ledger pruning, and conversation line models.

### Review panel UI

Keep `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart` as the high-level right-panel orchestration file in the existing `tastecode_ui.dart` part library.

Create focused `part of '../tastecode_ui.dart';` files beside it for cohesive sections such as:

- Workspace files panel and file action widgets.
- Right-panel tab binding and mode/scope presentation helpers.
- Browser launcher, browser toolbar, inspector details, element prompt card, and browser preview view.
- Markdown artifact header/view/document parsing.
- Mermaid diagram cards, toolbar, parser, graph/sequence layout, painters, and render status.
- Review diff scope selector, diff view, code review view, diff file/code/line widgets, and diff data classes.
- Todo progress header/sidebar/card/tile widgets if they remain in the review panel area.

### Composer UI

Keep `clients/flutter/tastecode_ui/lib/src/components/composer.dart` as the high-level composer orchestration file in the existing `tastecode_ui.dart` part library.

Create focused `part of '../tastecode_ui.dart';` files beside it for cohesive sections such as:

- Composer quick actions, slash command guide entries, popup, and rows.
- GSD product builder landing, header, tabs, cards, prompt panel, roadmap preview, workflow rail, command panels, and advanced details.
- New chat welcome banner and guide widgets.
- Composer text input, mobile quick actions, mobile attach skill menu, and mobile buttons.
- Composer footer, meta line, footer groups, git branch pill, provider/model menus, workflow menu, and permission menu.
- Skill picker action models and attach skill menu.
- Attachment strip, attachment chip, drop hint, queued input popup, and todo popup.

## Data flow and compatibility

Existing data flow must remain intact.

For `runtime_models.dart`:

- Existing consumers should continue importing `data/runtime_models.dart` or `tastecode_ui.dart` without source changes.
- JSON parsing, `copyWith`, `fromJson`, `toJson`, equality behavior, derived helpers, and exception messages must not change.
- Public classes, enums, typedefs, extensions, fields, methods, and constructors must keep their current names and signatures.
- Private helpers should move only with the closest owning domain. If a helper is shared across future files, keep it in the original entry file until a later behavior-preserving extraction can move it safely.

For `review_panel.dart` and `composer.dart`:

- Add empty part files and `part` declarations first.
- Move whole declarations unchanged where possible.
- Keep state ownership with the same `StatefulWidget`/`State` pair unless moving both declarations together.
- Preserve constructor parameters, callback wiring, keys, labels, semantics, visual density, and layout behavior.
- Keep shared helpers in the original entry file initially if extracting them would force redesign.

## Error handling and risk controls

Existing behavior is the contract. The implementation should not alter:

- API exception formatting.
- JSON parse fallback behavior.
- UI empty, loading, disabled, and error states.
- Browser preview error cards and inspector fallback behavior.
- Markdown and Mermaid fallback rendering.
- Diff notices, diff line classification, and file-card presentation.
- Attachment validation and display behavior.
- Provider/model menu disabled and loading states.
- Queued-input and todo popup states.

Risk controls:

- Confirm `git status --short` before changes and avoid staging unrelated files.
- Capture the baseline LOC and declaration map for the three target files.
- Run focused baseline tests before moving code.
- Move declarations mechanically instead of rewriting them.
- Keep commits small and scoped to one domain group or UI section.
- Avoid renaming classes, enums, fields, methods, keys, labels, callbacks, or fixtures.
- Avoid changing external imports unless required by Dart library mechanics.
- Run `dart format`, `flutter analyze`, and focused tests after each extraction stage.
- Leave tangled declarations in their original file rather than forcing a risky split.
- Exclude generated and local files such as `.dart_tool`, `.tastecode`, and managed worktrees from commits.

## Testing and acceptance criteria

### Baseline checks

Before implementation begins:

- Run `git status --short`.
- Capture LOC and declaration maps for `runtime_models.dart`, `review_panel.dart`, and `composer.dart`.
- Run focused baseline tests for runtime models, widgets, right panel, browser/markdown/diff behavior, and composer/GSD behavior where those tests exist.

### Incremental checks

After each domain or UI section move:

- Run `dart format` on touched Dart files.
- Run `flutter analyze` for `clients/flutter/tastecode_ui`.
- Run the smallest focused tests that cover the moved section.
- Run source-boundary checks confirming expected extracted files exist and moved declarations no longer remain in the original file.

### Final checks

At minimum, final verification should include:

- `flutter test test/runtime_models_test.dart`
- `flutter test test/widget_test.dart`
- Right-panel, browser, markdown, diff, composer, plugin, and GSD-focused tests if present.
- A source-boundary check for all expected extracted files and declarations.

### Acceptance criteria

- No intended UI, model, API, JSON, or runtime behavior changes.
- Existing imports through `data/runtime_models.dart` and `tastecode_ui.dart` still work.
- `runtime_models.dart`, `review_panel.dart`, and `composer.dart` are meaningfully smaller.
- New files are named by responsibility and have clear ownership.
- Each extracted file represents one feature or domain slice that can be understood independently.
- No unrelated generated, local, or worktree files are committed.

## Implementation planning note

The follow-up implementation plan should be split into small tasks and commits. It should start with source-boundary tests or scripted checks, then move code one group at a time. The plan should not introduce behavior changes or broad architecture cleanup beyond the mechanical file split described here.
