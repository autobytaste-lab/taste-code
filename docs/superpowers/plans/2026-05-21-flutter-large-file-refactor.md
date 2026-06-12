# Flutter Large File Mechanical Refactor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Split the largest TasteCode Flutter data and UI files into smaller responsibility-focused files without changing behavior.

**Architecture:** Use Dart `part` files to preserve private-symbol visibility and existing public imports. Keep `runtime_models.dart`, `review_panel.dart`, and `composer.dart` as compatibility/orchestration entry files while moving whole declarations mechanically into focused siblings. Validate each stage with source-boundary checks, `flutter analyze`, and focused Flutter tests.

**Tech Stack:** Flutter, Dart part libraries, Python extraction/check scripts, `flutter analyze`, `flutter test`.

---

## File Structure

### Create temporary refactor helpers

These helpers are implementation scaffolding and should be removed before the final commit unless the executor intentionally keeps them under a tracked `tool/` directory. The default plan removes them before final verification.

- Create: `scripts/refactor_extract_dart_declarations.py`
  - Extracts contiguous top-level Dart declarations from one source file to a destination file by start/end declaration names.
  - Preserves exact text to minimize behavior drift.
- Create: `scripts/check_flutter_large_file_refactor.py`
  - Verifies expected part files exist, expected declarations moved, and original entry files still contain their orchestration/facade declarations.

### Modify runtime model files

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Keep imports and public compatibility entry point.
  - Add `part` declarations.
  - Retain only declarations that are intentionally left because they are tangled or act as compatibility glue.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
  - `MessageRole`, `ConversationElementKind`, `ConversationDisplayMode`, `ChatModelRoute`, `ChatConversation`, `ConversationElement`, `ChatMessage`, `ChatAttachmentType`, `ChatAttachment`, `QueuedChatInput`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
  - `RuntimeWorkspaceEntry`, `RuntimeWorkspaceList`, auth models through `VoiceTranscription`, `TasteCodeApi`, `_TasteCodeAuthClient`, `TasteCodeApiErrorDetail`, `TasteCodeApiException`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
  - `WorkspaceSettingsEnvelope` through `TailnetDeviceTagPreview`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart`
  - Provider, AutoByTaste, skill, MCP, plugin, and plugin UI manifest models from `RuntimeProviderChoice` through `PluginRightSidebarActionItem`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart`
  - `RuntimeDiff`, `RuntimeGitAction`, `RuntimeGitActionApi`, `RuntimeGitActionResult`, `RuntimeGitStatus`, `RuntimeGitBranch`, `GitReviewComment`, `GitReviewCommentDraft`, `GitRunner`, and `_LocalGitStats`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart`
  - `RuntimeEvent` through `RuntimeSubmitResult`.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart`
  - `WorkforceLedgerPruneRequest` through `RuntimeWorkforceConversationLine`.

### Modify review panel files

- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Add new review/composer `part` declarations near the current `review_panel.dart` and `composer.dart` declarations.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Keep `_ReviewPanel` orchestration and any shared helpers intentionally left for compatibility.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart`
  - Workspace files panel and file action widgets.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart`
  - `ReviewPanelMode`, `ReviewDiffScope`, tab binding, scope selector, todo progress/sidebar widgets.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart`
  - Browser launcher, toolbar, inspector details, prompt card, and browser preview widgets.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart`
  - Markdown artifact tab/header/view/document/block classes.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart`
  - Mermaid cards, parser/layout classes, graph/sequence renderers, painters, toolbar, and status widgets.
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart`
  - Review diff view, code review view, notices, diff file/code/line widgets, diff data classes.

### Modify composer files

- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Keep `_Composer` orchestration and any shared constants/helpers intentionally left for compatibility.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart`
  - Quick actions, slash command guide entries, guide popup, guide rows, context progress.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart`
  - GSD product builder landing, header, tabs, home panel, roadmap preview, command/progress panels, prompts, chips, cards, and workflow rail.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart`
  - New chat welcome banner, guide widgets, and guide action model.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_input.dart`
  - Composer text input, mobile quick action scroller, mobile attach skill menu, and mobile composer buttons.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart`
  - Composer footer, meta line, footer group, git branch, and meta pill widgets.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart`
  - Skill picker action models, attach skill menu, workflow menu, permission menu, provider menu, and model menu.
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart`
  - Attachment strip, attachment chip, drop hint, queued input popup, todo popup, and todo popup state.

### Verification files

- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/scrollbar_regression_test.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`

---

### Task 1: Capture Baseline and Add Refactor Helper Scripts

**Files:**
- Create: `scripts/refactor_extract_dart_declarations.py`
- Create: `scripts/check_flutter_large_file_refactor.py`
- Read: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

- [ ] **Step 1: Confirm the working tree and note unrelated changes**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: unrelated working-tree changes may already exist, including current Flutter theme files. Do not stage unrelated files in this plan.

- [ ] **Step 2: Capture baseline LOC and top-level declarations**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code')
files = [
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart',
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart',
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart',
]
for rel in files:
    path = root / rel
    lines = path.read_text().splitlines()
    print(f'\n=== {rel} ({len(lines)} lines) ===')
    for number, line in enumerate(lines, 1):
        stripped = line.strip()
        if stripped.startswith(('class ', 'enum ', 'extension ', 'typedef ', 'mixin ', 'abstract class ')):
            print(f'{number:5d}: {stripped}')
PY
```

Expected: output shows approximately 11.4k lines for `runtime_models.dart`, 5.7k lines for `review_panel.dart`, and 4.9k lines for `composer.dart`.

- [ ] **Step 3: Create the declaration extraction helper**

Create `/Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py` with this exact content:

```python
#!/usr/bin/env python3
"""Move contiguous top-level Dart declarations between files.

The helper is intentionally simple: it finds the line containing the start
anchor declaration and moves through the line before the end anchor declaration.
It preserves the moved text byte-for-byte except for surrounding blank lines.
"""

from __future__ import annotations

import argparse
from pathlib import Path


def find_anchor(lines: list[str], anchor: str) -> int:
    prefixes = (
        f'class {anchor}',
        f'enum {anchor}',
        f'extension {anchor}',
        f'typedef {anchor}',
        f'mixin {anchor}',
        f'abstract class {anchor}',
    )
    for index, line in enumerate(lines):
        stripped = line.strip()
        if any(stripped.startswith(prefix) for prefix in prefixes):
            return index
    raise SystemExit(f'Anchor not found: {anchor}')


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--source', required=True)
    parser.add_argument('--dest', required=True)
    parser.add_argument('--part-header', required=True)
    parser.add_argument('--start', required=True)
    parser.add_argument('--end-before', required=True)
    parser.add_argument('--append', action='store_true')
    args = parser.parse_args()

    source = Path(args.source)
    dest = Path(args.dest)
    source_lines = source.read_text().splitlines(keepends=True)
    start_index = find_anchor(source_lines, args.start)
    end_index = find_anchor(source_lines, args.end_before)
    if end_index <= start_index:
        raise SystemExit(f'end-before anchor {args.end_before} occurs before start anchor {args.start}')

    moved = source_lines[start_index:end_index]
    remaining = source_lines[:start_index] + source_lines[end_index:]
    source.write_text(''.join(remaining).replace('\n\n\n\n', '\n\n'))

    header = args.part_header.rstrip() + '\n\n'
    if args.append and dest.exists():
        existing = dest.read_text().rstrip() + '\n\n'
        if not existing.startswith(args.part_header.rstrip()):
            raise SystemExit(f'{dest} does not start with expected part header')
        dest.write_text(existing + ''.join(moved).strip() + '\n')
    else:
        dest.write_text(header + ''.join(moved).strip() + '\n')


if __name__ == '__main__':
    main()
```

- [ ] **Step 4: Create the source-boundary check script**

Create `/Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py` with this exact content:

```python
#!/usr/bin/env python3
"""Check mechanical Flutter large-file refactor boundaries."""

from __future__ import annotations

from pathlib import Path

ROOT = Path('/Users/dev/autobytaste/taste-code')

EXPECTED_FILES = [
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_input.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart',
]

MOVED_DECLARATIONS = {
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart': [
        'class ChatConversation',
        'class TasteCodeApi',
        'class WorkspaceSettingsEnvelope',
        'class RuntimeProviderChoice',
        'class RuntimeDiff',
        'class RuntimeEvent',
        'class RuntimeWorkforce',
    ],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart': [
        'class _WorkspaceFilesPanel',
        'enum ReviewPanelMode',
        'class _BrowserLauncherView',
        'class _MarkdownArtifactView',
        'class _MermaidDiagramCard',
        'class _ReviewDiffView',
    ],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart': [
        'class _SlashCommandGuideEntry',
        'class _GSDProductBuilderLanding',
        'class _NewChatWelcomeBanner',
        'class _ComposerTextInput',
        'class _ComposerFooter',
        'class _WorkflowModeMenu',
        'class _AttachmentStrip',
    ],
}

ENTRY_DECLARATIONS = {
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart': ['class _ReviewPanel'],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart': ['class _Composer'],
}


def read(rel: str) -> str:
    return (ROOT / rel).read_text()


def main() -> None:
    missing = [rel for rel in EXPECTED_FILES if not (ROOT / rel).exists()]
    if missing:
        raise SystemExit('Missing expected files:\n' + '\n'.join(missing))

    for rel in EXPECTED_FILES:
        text = read(rel)
        if rel.endswith('.dart') and 'runtime_models_' in rel:
            expected = "part of 'runtime_models.dart';"
        else:
            expected = "part of '../tastecode_ui.dart';"
        if expected not in text.splitlines()[:3]:
            raise SystemExit(f'{rel} does not start with {expected!r}')

    for rel, declarations in MOVED_DECLARATIONS.items():
        text = read(rel)
        for declaration in declarations:
            if declaration in text:
                raise SystemExit(f'{declaration} still appears in {rel}')

    for rel, declarations in ENTRY_DECLARATIONS.items():
        text = read(rel)
        for declaration in declarations:
            if declaration not in text:
                raise SystemExit(f'{declaration} missing from {rel}')

    print('Flutter large-file refactor boundary check passed.')


if __name__ == '__main__':
    main()
```

- [ ] **Step 5: Make the scripts executable and run syntax checks**

Run:

```bash
chmod +x /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
python3 -m py_compile /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
```

Expected: command exits with status 0 and prints no Python syntax errors.

- [ ] **Step 6: Run focused baseline Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart test/right_panel_tabs_test.dart test/browser_preview_test.dart test/conversation_mermaid_display_test.dart test/scrollbar_regression_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: tests pass before the refactor. If a test fails due to known unrelated working-tree changes, record the failing test name and failure summary in the execution notes before continuing.

- [ ] **Step 7: Commit helper scripts**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
git -C /Users/dev/autobytaste/taste-code commit -m "chore: add flutter large file refactor helpers"
```

Expected: commit contains only the two helper scripts.

---

### Task 2: Split Runtime Models into Data Part Files

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`

- [ ] **Step 1: Add runtime model part declarations**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
path = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart')
text = path.read_text()
insert_after = "import 'todo_models.dart';\n"
parts = """
part 'runtime_models_chat.dart';
part 'runtime_models_api.dart';
part 'runtime_models_settings.dart';
part 'runtime_models_plugins.dart';
part 'runtime_models_git.dart';
part 'runtime_models_runtime.dart';
part 'runtime_models_workforce.dart';
"""
if parts.strip() not in text:
    if insert_after not in text:
        raise SystemExit('Expected import anchor not found')
    text = text.replace(insert_after, insert_after + parts, 1)
path.write_text(text)
PY
```

Expected: `runtime_models.dart` contains seven `part` declarations after its existing imports.

- [ ] **Step 2: Extract chat models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start MessageRole \
  --end-before RuntimeWorkspaceEntry
```

Expected: chat and conversation declarations move to `runtime_models_chat.dart`; `RuntimeWorkspaceEntry` remains in `runtime_models.dart`.

- [ ] **Step 3: Extract API and auth models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start RuntimeWorkspaceEntry \
  --end-before WorkspaceSettingsEnvelope
```

Expected: workspace list, auth, transcription, API client, auth client, and API exception declarations move to `runtime_models_api.dart`.

- [ ] **Step 4: Extract settings and Tailscale models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start WorkspaceSettingsEnvelope \
  --end-before RuntimeProviderChoice
```

Expected: settings, monitor, session persistence, and Tailscale declarations move to `runtime_models_settings.dart`.

- [ ] **Step 5: Extract provider, skill, MCP, and plugin models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start RuntimeProviderChoice \
  --end-before RuntimeDiff
```

Expected: provider, AutoByTaste, skill, MCP, plugin, and plugin UI manifest declarations move to `runtime_models_plugins.dart`.

- [ ] **Step 6: Extract git and review models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start RuntimeDiff \
  --end-before RuntimeEvent
```

Expected: diff, git status/action, review comment, runner typedef, and local git stats declarations move to `runtime_models_git.dart`.

- [ ] **Step 7: Extract runtime event, terminal, log, ask, context, and submit models**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart \
  --part-header "part of 'runtime_models.dart';" \
  --start RuntimeEvent \
  --end-before WorkforceLedgerPruneRequest
```

Expected: runtime event, UI error, tool, terminal, log, ask, context, compaction, provider, and submit result declarations move to `runtime_models_runtime.dart`.

- [ ] **Step 8: Extract workforce models through end of file**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
source = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart')
dest = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart')
lines = source.read_text().splitlines(keepends=True)
start = None
for index, line in enumerate(lines):
    if line.strip().startswith('class WorkforceLedgerPruneRequest'):
        start = index
        break
if start is None:
    raise SystemExit('class WorkforceLedgerPruneRequest not found')
moved = lines[start:]
remaining = lines[:start]
source.write_text(''.join(remaining).rstrip() + '\n')
dest.write_text("part of 'runtime_models.dart';\n\n" + ''.join(moved).strip() + '\n')
PY
```

Expected: workforce declarations move to `runtime_models_workforce.dart`; `runtime_models.dart` contains imports, part declarations, and no moved domain declarations.

- [ ] **Step 9: Format runtime model files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_models.dart lib/src/data/runtime_models_chat.dart lib/src/data/runtime_models_api.dart lib/src/data/runtime_models_settings.dart lib/src/data/runtime_models_plugins.dart lib/src/data/runtime_models_git.dart lib/src/data/runtime_models_runtime.dart lib/src/data/runtime_models_workforce.dart
```

Expected: formatter completes without syntax errors.

- [ ] **Step 10: Run runtime model focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: tests pass.

- [ ] **Step 11: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: analyzer passes or reports only pre-existing unrelated warnings. New errors from the split must be fixed before continuing.

- [ ] **Step 12: Commit runtime model split**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): split runtime model domains"
```

Expected: commit contains only runtime model files.

---

### Task 3: Split Review Panel into Focused Part Files

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add review panel part declarations**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
path = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart')
text = path.read_text()
old = "part 'components/review_panel.dart';\n"
new = """part 'components/review_panel.dart';
part 'components/review_panel_workspace.dart';
part 'components/review_panel_tabs.dart';
part 'components/review_panel_browser.dart';
part 'components/review_panel_artifacts.dart';
part 'components/review_panel_mermaid.dart';
part 'components/review_panel_diff.dart';
"""
if new not in text:
    if old not in text:
        raise SystemExit('review_panel part declaration not found')
    text = text.replace(old, new, 1)
path.write_text(text)
PY
```

Expected: new review panel part declarations appear immediately after `components/review_panel.dart`.

- [ ] **Step 2: Extract workspace file panel declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _WorkspaceFilesPanel \
  --end-before ReviewPanelMode
```

Expected: `_WorkspaceFilesPanel`, its state, file node, and file action widgets move to `review_panel_workspace.dart`.

- [ ] **Step 3: Extract tab, scope, and todo sidebar declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start ReviewPanelMode \
  --end-before _BrowserLauncherHeader
```

Expected: review panel mode/scope, tab bindings, scope selector, and todo widgets move to `review_panel_tabs.dart`.

- [ ] **Step 4: Extract browser preview declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _BrowserLauncherHeader \
  --end-before _MarkdownArtifactHeader
```

Expected: browser launcher/header/toolbar/details/prompt/browser panel declarations move to `review_panel_browser.dart`.

- [ ] **Step 5: Extract markdown artifact declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _MarkdownArtifactHeader \
  --end-before _MermaidDiagramCard
```

Expected: markdown artifact header, empty tabs view, artifact view, document, document state, and artifact block declarations move to `review_panel_artifacts.dart`.

- [ ] **Step 6: Extract Mermaid declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _MermaidDiagramCard \
  --end-before _ReviewDiffView
```

Expected: Mermaid card, toolbar, parser/source, layout, graph/sequence views, painters, and render status declarations move to `review_panel_mermaid.dart`.

- [ ] **Step 7: Extract diff review declarations through end of file**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
source = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart')
dest = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart')
lines = source.read_text().splitlines(keepends=True)
start = None
for index, line in enumerate(lines):
    if line.strip().startswith('class _ReviewDiffView'):
        start = index
        break
if start is None:
    raise SystemExit('class _ReviewDiffView not found')
moved = lines[start:]
remaining = lines[:start]
source.write_text(''.join(remaining).rstrip() + '\n')
dest.write_text("part of '../tastecode_ui.dart';\n\n" + ''.join(moved).strip() + '\n')
PY
```

Expected: diff review widgets and data classes move to `review_panel_diff.dart`; `_ReviewPanel` remains in `review_panel.dart`.

- [ ] **Step 8: Format review panel files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/review_panel.dart lib/src/components/review_panel_workspace.dart lib/src/components/review_panel_tabs.dart lib/src/components/review_panel_browser.dart lib/src/components/review_panel_artifacts.dart lib/src/components/review_panel_mermaid.dart lib/src/components/review_panel_diff.dart
```

Expected: formatter completes without syntax errors.

- [ ] **Step 9: Run review panel focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart test/browser_preview_test.dart test/conversation_mermaid_display_test.dart test/widget_test.dart
```

Expected: tests pass.

- [ ] **Step 10: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: analyzer passes or reports only pre-existing unrelated warnings. New errors from the split must be fixed before continuing.

- [ ] **Step 11: Commit review panel split**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): split review panel parts"
```

Expected: commit contains only review panel files and `tastecode_ui.dart` part declarations.

---

### Task 4: Split Composer into Focused Part Files

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_input.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/scrollbar_regression_test.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add composer part declarations**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
path = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart')
text = path.read_text()
old = "part 'components/composer.dart';\n"
new = """part 'components/composer.dart';
part 'components/composer_actions.dart';
part 'components/composer_gsd.dart';
part 'components/composer_welcome.dart';
part 'components/composer_input.dart';
part 'components/composer_footer.dart';
part 'components/composer_menus.dart';
part 'components/composer_attachments.dart';
"""
if new not in text:
    if old not in text:
        raise SystemExit('composer part declaration not found')
    text = text.replace(old, new, 1)
path.write_text(text)
PY
```

Expected: new composer part declarations appear immediately after `components/composer.dart`.

- [ ] **Step 2: Extract quick action and slash guide declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _ComposerQuickActions \
  --end-before _GSDProductBuilderLanding
```

Expected: composer quick actions, slash command guide, slash guide row, and context progress declarations move to `composer_actions.dart`.

- [ ] **Step 3: Extract GSD declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _GSDProductBuilderLanding \
  --end-before _NewChatWelcomeBanner
```

Expected: all GSD product builder declarations move to `composer_gsd.dart`.

- [ ] **Step 4: Extract welcome banner declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _NewChatWelcomeBanner \
  --end-before _Composer
```

Expected: new chat welcome banner, guide, guide chip, and guide action declarations move to `composer_welcome.dart`; `_Composer` remains in `composer.dart`.

- [ ] **Step 5: Extract composer text input and mobile declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_input.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _ComposerTextInput \
  --end-before _ComposerFooter
```

Expected: composer text input, mobile quick action scroller, mobile attach skill menu, and mobile composer button declarations move to `composer_input.dart`.

- [ ] **Step 6: Extract footer and meta declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _ComposerFooter \
  --end-before _ComposerAttachSkillMenu
```

Expected: composer footer, meta line, footer group, git branch, and meta pill declarations move to `composer_footer.dart`.

- [ ] **Step 7: Extract menu declarations**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py \
  --source /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  --dest /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart \
  --part-header "part of '../tastecode_ui.dart';" \
  --start _ComposerAttachSkillMenu \
  --end-before _AttachmentStrip
```

Expected: attach skill menu, skill picker actions, workflow menu, permission menu, provider menu, and model menu declarations move to `composer_menus.dart`.

- [ ] **Step 8: Extract attachment and popup declarations through end of file**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
source = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart')
dest = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart')
lines = source.read_text().splitlines(keepends=True)
start = None
for index, line in enumerate(lines):
    if line.strip().startswith('class _AttachmentStrip'):
        start = index
        break
if start is None:
    raise SystemExit('class _AttachmentStrip not found')
moved = lines[start:]
remaining = lines[:start]
source.write_text(''.join(remaining).rstrip() + '\n')
dest.write_text("part of '../tastecode_ui.dart';\n\n" + ''.join(moved).strip() + '\n')
PY
```

Expected: attachment strip/chip, drop hint, queued input popup, todo popup, and todo popup state move to `composer_attachments.dart`; `_Composer` remains in `composer.dart`.

- [ ] **Step 9: Format composer files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/composer.dart lib/src/components/composer_actions.dart lib/src/components/composer_gsd.dart lib/src/components/composer_welcome.dart lib/src/components/composer_input.dart lib/src/components/composer_footer.dart lib/src/components/composer_menus.dart lib/src/components/composer_attachments.dart
```

Expected: formatter completes without syntax errors.

- [ ] **Step 10: Run composer focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/scrollbar_regression_test.dart test/right_panel_tabs_test.dart
```

Expected: tests pass.

- [ ] **Step 11: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: analyzer passes or reports only pre-existing unrelated warnings. New errors from the split must be fixed before continuing.

- [ ] **Step 12: Commit composer split**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_input.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): split composer parts"
```

Expected: commit contains only composer files and `tastecode_ui.dart` part declarations.

---

### Task 5: Final Boundary Verification and Helper Cleanup

**Files:**
- Modify: `scripts/refactor_extract_dart_declarations.py`
- Modify: `scripts/check_flutter_large_file_refactor.py`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/scrollbar_regression_test.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`

- [ ] **Step 1: Run source-boundary check**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
```

Expected: prints `Flutter large-file refactor boundary check passed.`

- [ ] **Step 2: Capture final LOC and declaration map**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code')
files = [
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart',
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart',
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart',
]
for rel in files:
    path = root / rel
    lines = path.read_text().splitlines()
    print(f'{rel}: {len(lines)} lines')
PY
```

Expected: the three original files are meaningfully smaller than their baseline sizes, and extracted files contain the moved declarations.

- [ ] **Step 3: Run final focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart test/right_panel_tabs_test.dart test/browser_preview_test.dart test/conversation_mermaid_display_test.dart test/scrollbar_regression_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: tests pass.

- [ ] **Step 4: Run final analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: analyzer passes or reports only pre-existing unrelated warnings. New errors from the refactor must be fixed.

- [ ] **Step 5: Remove temporary helper scripts**

Run:

```bash
rm /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
```

Expected: temporary helper scripts are removed because their checks have already passed.

- [ ] **Step 6: Confirm final staged diff excludes unrelated files**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --name-only --cached
```

Expected: unstaged unrelated files may exist, but the final cleanup commit should include only helper-script deletions if the scripts were committed in Task 1.

- [ ] **Step 7: Commit helper cleanup**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add -u /Users/dev/autobytaste/taste-code/scripts/refactor_extract_dart_declarations.py /Users/dev/autobytaste/taste-code/scripts/check_flutter_large_file_refactor.py
git -C /Users/dev/autobytaste/taste-code commit -m "chore: remove flutter refactor helpers"
```

Expected: commit removes only the temporary helper scripts.

- [ ] **Step 8: Final status report**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: no refactor files remain uncommitted. Any unrelated pre-existing modified files are clearly listed and not staged.
