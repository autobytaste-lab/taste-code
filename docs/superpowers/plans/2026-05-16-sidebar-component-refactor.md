# Sidebar Component Refactor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Split `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart` into smaller focused component part files while preserving existing UI behavior exactly.

**Architecture:** Keep the existing `tastecode_ui.dart` shared-library `part` architecture. Move private sidebar, settings, history, project, and plugin marketplace widgets/helpers into responsibility-focused component files without changing state ownership, public APIs, visual layout, labels, keys, or callback behavior.

**Tech Stack:** Flutter, Dart, `part` files, `flutter analyze`, `flutter test`, Python one-off extraction scripts.

---

## File Structure

Create these files under `clients/flutter/tastecode_ui/lib/src/components/`:

- `sidebar_controls.dart`
  - Sidebar action/search/header/hover widgets.
  - `_SidebarResizeHandle` and `_SidebarResizeHandleState`.

- `sidebar_history.dart`
  - Standalone chat row.
  - Conversation status line and status helper functions.
  - Project history tree and row widgets.

- `sidebar_projects.dart`
  - Project row widget.
  - Add-project dialog and validation state.

- `sidebar_settings.dart`
  - Settings footer and section widgets.
  - Settings dialog and state.
  - Settings form widgets and settings value helper functions.

- `plugin_marketplace_page.dart`
  - Plugin marketplace enums.
  - `_PluginMarketplacePage` and `_PluginMarketplacePageState`.

- `plugin_marketplace_widgets.dart`
  - Plugin guide dialog.
  - Plugin tab/top/filter/detail/hero/install/error/empty widgets.
  - Plugin marketplace helper classes and helper functions.

Modify these existing files:

- `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Add new `part` declarations beside `part 'components/sidebar.dart';`.

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Keep `part of '../tastecode_ui.dart';` and `_ProjectSidebar` only.
  - Remove extracted classes/helpers after they are moved to focused files.

Validation files/commands:

- `clients/flutter/tastecode_ui/test/widget_test.dart`
- `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- `flutter analyze`
- `flutter test test/widget_test.dart test/mcp_connect_plugin_ui_test.dart test/runtime_models_test.dart`

---

### Task 1: Capture Baseline and Guard the Refactor Scope

**Files:**
- Read: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Read: `docs/AutoByTaste/specs/2026-05-16-sidebar-component-refactor-design.md`

- [ ] **Step 1: Confirm the working tree before touching code**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: existing unrelated modified files may appear. Do not stage or commit unrelated files. The implementation commits in this plan must include only files touched by the sidebar split.

- [ ] **Step 2: Record current sidebar symbol boundaries**

Run:

```bash
grep -nE '^(class|enum|String |Color |IconData |List<|PluginRightSidebarActionItem|dynamic |_PluginLogoStyle)' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart
```

Expected: output includes these anchors:

```text
class _ProjectSidebar
class _StandaloneChatRow
class _SettingsFooter
enum _SettingsDialogSection
class _SidebarResizeHandle
class _SidebarAction
class _ProjectRow
class _ProjectHistoryTree
class _AddProjectDialog
enum _PluginMarketplaceTab
class _PluginMarketplacePage
class _PluginMcpGuideDialog
class _ProjectHistoryRow
```

- [ ] **Step 3: Run focused baseline tests before refactoring**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/mcp_connect_plugin_ui_test.dart test/runtime_models_test.dart
```

Expected: tests pass before the refactor. If they fail due to pre-existing unrelated changes, copy the failing test names and failure summaries into the task notes before continuing.

---

### Task 2: Add New Part Files and Declarations

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart`

- [ ] **Step 1: Create empty focused part files**

Run:

```bash
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
cat > /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart <<'EOF'
part of '../tastecode_ui.dart';
EOF
```

Expected: all six files exist and contain only the part header.

- [ ] **Step 2: Add part declarations to the shared library**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
path = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart')
text = path.read_text()
old = "part 'components/sidebar.dart';\n"
new = """part 'components/sidebar.dart';
part 'components/sidebar_controls.dart';
part 'components/sidebar_history.dart';
part 'components/sidebar_projects.dart';
part 'components/sidebar_settings.dart';
part 'components/plugin_marketplace_page.dart';
part 'components/plugin_marketplace_widgets.dart';
"""
if new not in text:
    if old not in text:
        raise SystemExit('Expected sidebar part declaration not found')
    text = text.replace(old, new, 1)
path.write_text(text)
PY
```

Expected: `tastecode_ui.dart` lists the new part files immediately after `components/sidebar.dart`.

- [ ] **Step 3: Format the declaration/file additions**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/sidebar_controls.dart lib/src/components/sidebar_history.dart lib/src/components/sidebar_projects.dart lib/src/components/sidebar_settings.dart lib/src/components/plugin_marketplace_page.dart lib/src/components/plugin_marketplace_widgets.dart
```

Expected: formatter completes without syntax errors.

- [ ] **Step 4: Commit the part-file scaffold**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): add sidebar component part files"
```

Expected: commit succeeds and contains only the shared library declaration plus empty part files.

---

### Task 3: Move Sidebar Controls and Resize Handle

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart`

- [ ] **Step 1: Move the controls chunk by symbol anchors**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'sidebar_controls.dart'
text = source.read_text()
start = text.index('class _SidebarResizeHandle extends StatefulWidget')
end = text.index('class _ProjectRow extends StatefulWidget')
chunk = text[start:end].strip() + '\n'
source.write_text(text[:start].rstrip() + '\n\n' + text[end:].lstrip())
target.write_text("part of '../tastecode_ui.dart';\n\n" + chunk)
PY
```

Expected: `sidebar_controls.dart` contains `_SidebarResizeHandle`, `_SidebarAction`, `_SidebarSearchField`, `_SidebarSectionHeader`, and `_HoverReveal`. `sidebar.dart` no longer contains those symbols.

- [ ] **Step 2: Verify controls moved and project row stayed in sidebar for now**

Run:

```bash
grep -nE 'class _SidebarResizeHandle|class _SidebarAction|class _SidebarSearchField|class _SidebarSectionHeader|class _HoverReveal|class _ProjectRow' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart
```

Expected: controls symbols appear in `sidebar_controls.dart`; `_ProjectRow` appears in `sidebar.dart`.

- [ ] **Step 3: Format and analyze after the move**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/sidebar_controls.dart
flutter analyze
```

Expected: formatter succeeds and analyzer reports no new errors caused by the move.

- [ ] **Step 4: Commit controls extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract sidebar controls"
```

Expected: commit contains only `sidebar.dart` and `sidebar_controls.dart` changes.

---

### Task 4: Move Sidebar Chat and Project History Components

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart`

- [ ] **Step 1: Move standalone chat/status helpers, history tree, and history row**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'sidebar_history.dart'
text = source.read_text()
chunks = []
for start_marker, end_marker in [
    ('class _StandaloneChatRow extends StatelessWidget', 'class _SettingsFooter extends StatelessWidget'),
    ('class _ProjectHistoryTree extends StatefulWidget', 'class _AddProjectDialog extends StatefulWidget'),
    ('class _ProjectHistoryRow extends StatefulWidget', None),
]:
    start = text.index(start_marker)
    end = len(text) if end_marker is None else text.index(end_marker)
    chunks.append(text[start:end].strip() + '\n')
    text = text[:start].rstrip() + '\n\n' + text[end:].lstrip()
source.write_text(text)
target.write_text("part of '../tastecode_ui.dart';\n\n" + '\n'.join(chunks))
PY
```

Expected: `sidebar_history.dart` contains `_StandaloneChatRow`, `_ConversationStatusLine`, status helper functions, `_ProjectHistoryTree`, and `_ProjectHistoryRow`. `sidebar.dart` no longer contains those symbols.

- [ ] **Step 2: Verify history symbols moved**

Run:

```bash
grep -nE 'class _StandaloneChatRow|class _ConversationStatusLine|_sidebarConversationStatusLabel|class _ProjectHistoryTree|class _ProjectHistoryRow|class _SettingsFooter|class _AddProjectDialog' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart
```

Expected: history symbols appear in `sidebar_history.dart`; `_SettingsFooter` and `_AddProjectDialog` still appear in `sidebar.dart`.

- [ ] **Step 3: Format and run targeted sidebar-related tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/sidebar_history.dart
flutter test test/widget_test.dart
```

Expected: widget tests pass, or failures are documented as pre-existing/unrelated before continuing.

- [ ] **Step 4: Commit history extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract sidebar history widgets"
```

Expected: commit contains only `sidebar.dart` and `sidebar_history.dart` changes.

---

### Task 5: Move Project Row and Add-Project Dialog

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart`

- [ ] **Step 1: Move project row and add-project dialog chunks**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'sidebar_projects.dart'
text = source.read_text()
chunks = []
for start_marker, end_marker in [
    ('class _ProjectRow extends StatefulWidget', 'class _AddProjectDialog extends StatefulWidget'),
    ('class _AddProjectDialog extends StatefulWidget', 'enum _PluginMarketplaceTab'),
]:
    start = text.index(start_marker)
    end = text.index(end_marker)
    chunks.append(text[start:end].strip() + '\n')
    text = text[:start].rstrip() + '\n\n' + text[end:].lstrip()
source.write_text(text)
target.write_text("part of '../tastecode_ui.dart';\n\n" + '\n'.join(chunks))
PY
```

Expected: `sidebar_projects.dart` contains `_ProjectRow`, `_ProjectRowState`, `_AddProjectDialog`, and `_AddProjectDialogState`. `sidebar.dart` no longer contains those symbols.

- [ ] **Step 2: Verify project symbols moved**

Run:

```bash
grep -nE 'class _ProjectRow|class _AddProjectDialog|enum _PluginMarketplaceTab' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart
```

Expected: project symbols appear in `sidebar_projects.dart`; `_PluginMarketplaceTab` still appears in `sidebar.dart`.

- [ ] **Step 3: Format and run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/sidebar_projects.dart
flutter test test/widget_test.dart
```

Expected: widget tests pass, or failures are documented as pre-existing/unrelated before continuing.

- [ ] **Step 4: Commit project extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract sidebar project widgets"
```

Expected: commit contains only `sidebar.dart` and `sidebar_projects.dart` changes.

---

### Task 6: Move Settings Components and Helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`

- [ ] **Step 1: Move settings footer, dialog, form widgets, and helper functions**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'sidebar_settings.dart'
text = source.read_text()
start = text.index('class _SettingsFooter extends StatelessWidget')
end = text.index('enum _PluginMarketplaceTab')
chunk = text[start:end].strip() + '\n'
source.write_text(text[:start].rstrip() + '\n\n' + text[end:].lstrip())
target.write_text("part of '../tastecode_ui.dart';\n\n" + chunk)
PY
```

Expected: `sidebar_settings.dart` contains `_SettingsFooter`, `_SettingsDialogSection`, `_SettingsDialog`, settings form widgets, `_SettingsValueType`, `_SettingsAddedValue`, and settings helper functions. `sidebar.dart` no longer contains settings symbols.

- [ ] **Step 2: Verify settings symbols moved**

Run:

```bash
grep -nE 'class _SettingsFooter|enum _SettingsDialogSection|class _SettingsDialog|class _SettingsFormTextField|enum _SettingsValueType|enum _PluginMarketplaceTab' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart
```

Expected: settings symbols appear in `sidebar_settings.dart`; `_PluginMarketplaceTab` still appears in `sidebar.dart`.

- [ ] **Step 3: Format, analyze, and run settings-touching widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/sidebar_settings.dart
flutter analyze
flutter test test/widget_test.dart
```

Expected: analyzer and widget tests pass, or failures are documented as pre-existing/unrelated before continuing.

- [ ] **Step 4: Commit settings extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract sidebar settings widgets"
```

Expected: commit contains only `sidebar.dart` and `sidebar_settings.dart` changes.

---

### Task 7: Move Plugin Marketplace Page State

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`

- [ ] **Step 1: Move plugin marketplace enums and page state**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'plugin_marketplace_page.dart'
text = source.read_text()
start = text.index('enum _PluginMarketplaceTab')
end = text.index('class _PluginMcpGuideDialog extends StatefulWidget')
chunk = text[start:end].strip() + '\n'
source.write_text(text[:start].rstrip() + '\n\n' + text[end:].lstrip())
target.write_text("part of '../tastecode_ui.dart';\n\n" + chunk)
PY
```

Expected: `plugin_marketplace_page.dart` contains `_PluginMarketplaceTab`, `_PluginAvailabilityFilter`, `_PluginBuilderFilter`, `_PluginMarketplacePage`, and `_PluginMarketplacePageState`. `sidebar.dart` no longer contains those symbols.

- [ ] **Step 2: Verify marketplace page symbols moved**

Run:

```bash
grep -nE 'enum _PluginMarketplaceTab|class _PluginMarketplacePage|class _PluginMcpGuideDialog' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart
```

Expected: marketplace page symbols appear in `plugin_marketplace_page.dart`; `_PluginMcpGuideDialog` still appears in `sidebar.dart`.

- [ ] **Step 3: Format and run plugin-focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/plugin_marketplace_page.dart
flutter test test/mcp_connect_plugin_ui_test.dart
```

Expected: plugin UI tests pass, or failures are documented as pre-existing/unrelated before continuing.

- [ ] **Step 4: Commit marketplace page extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract plugin marketplace page"
```

Expected: commit contains only `sidebar.dart` and `plugin_marketplace_page.dart` changes.

---

### Task 8: Move Plugin Marketplace Widgets and Helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart`

- [ ] **Step 1: Move remaining plugin marketplace widgets and helper functions**

Run:

```bash
python3 - <<'PY'
from pathlib import Path
root = Path('/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components')
source = root / 'sidebar.dart'
target = root / 'plugin_marketplace_widgets.dart'
text = source.read_text()
start = text.index('class _PluginMcpGuideDialog extends StatefulWidget')
chunk = text[start:].strip() + '\n'
source.write_text(text[:start].rstrip() + '\n')
target.write_text("part of '../tastecode_ui.dart';\n\n" + chunk)
PY
```

Expected: `plugin_marketplace_widgets.dart` contains `_PluginMcpGuideDialog`, plugin detail widgets, plugin helper classes, and plugin helper functions. `sidebar.dart` now contains only `_ProjectSidebar` plus the part header.

- [ ] **Step 2: Verify sidebar.dart is focused**

Run:

```bash
wc -l /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart

grep -nE 'class _ProjectSidebar|class _Plugin|class _Settings|class _SidebarAction|class _ProjectRow|class _ProjectHistory|class _AddProjectDialog' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart
```

Expected: `sidebar.dart` is much smaller than the original roughly 7,000 lines. The grep output should show `_ProjectSidebar` and no extracted plugin/settings/control/project/history classes.

- [ ] **Step 3: Verify plugin widget symbols moved**

Run:

```bash
grep -nE 'class _PluginMcpGuideDialog|class _PluginDetailHeader|class _PluginInstallControl|class _PluginEmptyState|_pluginIncludeItems|_pluginLogoStyle' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
```

Expected: all listed plugin symbols appear in `plugin_marketplace_widgets.dart`.

- [ ] **Step 4: Format and run plugin-focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/components/plugin_marketplace_widgets.dart
flutter test test/mcp_connect_plugin_ui_test.dart
```

Expected: plugin UI tests pass, or failures are documented as pre-existing/unrelated before continuing.

- [ ] **Step 5: Commit plugin widgets extraction**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): extract plugin marketplace widgets"
```

Expected: commit contains only `sidebar.dart` and `plugin_marketplace_widgets.dart` changes.

---

### Task 9: Final Validation and Refactor Cleanup

**Files:**
- Modify only if needed: files created or modified in Tasks 2-8
- Read: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`

- [ ] **Step 1: Run full formatting for changed Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format \
  lib/src/tastecode_ui.dart \
  lib/src/components/sidebar.dart \
  lib/src/components/sidebar_controls.dart \
  lib/src/components/sidebar_history.dart \
  lib/src/components/sidebar_projects.dart \
  lib/src/components/sidebar_settings.dart \
  lib/src/components/plugin_marketplace_page.dart \
  lib/src/components/plugin_marketplace_widgets.dart
```

Expected: formatter completes without syntax errors.

- [ ] **Step 2: Run Flutter analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: analyzer passes. If analyzer reports unused declarations or ordering issues caused by extraction, fix only those issues and rerun this command.

- [ ] **Step 3: Run relevant Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/mcp_connect_plugin_ui_test.dart test/runtime_models_test.dart
```

Expected: tests pass. If failures occur, inspect whether the failure is caused by the refactor. Fix refactor-caused failures without changing intended behavior.

- [ ] **Step 4: Check for direct imports in new part files**

Run:

```bash
grep -nE '^(import|export) ' \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
```

Expected: no output. New files must rely on `part of '../tastecode_ui.dart';`, not direct imports.

- [ ] **Step 5: Check final file sizes**

Run:

```bash
wc -l \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
```

Expected: `sidebar.dart` is significantly smaller than the original roughly 7,000 lines and focused on `_ProjectSidebar` composition.

- [ ] **Step 6: Commit final validation fixes if any were needed**

Run this only if Step 2 or Step 3 required additional code fixes after the extraction commits:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_controls.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_projects.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): validate sidebar component split"
```

Expected: commit succeeds if fixes were needed. If no fixes were needed, skip this step and note that validation passed on the extraction commits.

---

## Self-Review

Spec coverage:

- The plan keeps `part` architecture and adds focused component part files in Task 2.
- The plan moves sidebar controls and resize handle in Task 3.
- The plan moves standalone chat and project history components in Task 4.
- The plan moves project row and add-project dialog in Task 5.
- The plan moves settings dialog/forms/helpers in Task 6.
- The plan moves plugin marketplace page state and widgets/helpers in Tasks 7 and 8.
- The plan validates formatting, analyzer, tests, no direct imports, and final file size in Task 9.

Placeholder scan:

- The plan contains no unfinished placeholder markers.
- Every code-changing step includes the exact command or script to run.
- Test commands and expected results are explicit.

Type consistency:

- File names match the approved spec.
- Symbol names match the current `sidebar.dart` private classes/helpers.
- All new files use `part of '../tastecode_ui.dart';` and therefore keep private symbol access within the existing library.
