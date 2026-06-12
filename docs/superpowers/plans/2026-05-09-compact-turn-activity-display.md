# Compact Turn Activity Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the separate tool-call blocks and highlighted files-changed card in TasteCode UI conversations with one compact, expandable per-turn activity line.

**Architecture:** Add small presentation-helper models/functions that summarize turn activity from existing `RuntimeTool` and `TurnToolSummary` data, then use a new `_TurnActivitySummary` widget in `conversation.dart`. Completed assistant turns render a single plain collapsed row by default; expanded details show friendly summaries and changed files without raw JSON unless the user opens full detail.

**Tech Stack:** Flutter/Dart, existing `tastecode_ui/main.dart` part-file structure, `flutter_test`, existing presentation helpers in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`.

---

## File Structure

Modify:

- `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Add `TurnActivityStatus`, `TurnActivitySummaryDisplay`, `TurnActivityToolDisplay`, `buildTurnActivitySummaryDisplay`, and formatting helpers.
  - Keep this file responsible for deriving display data from runtime models.

- `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Update `_MessageView` to render one `_TurnActivitySummary` for assistant turn activity.
  - Add `_TurnActivitySummary`, `_TurnActivityToolDetailRow`, `_TurnActivityChangedFileRow`, and a small `+N more files` row.
  - Keep existing artifact callbacks and full-detail actions.
  - Prevent completed-turn tool display elements from rendering separate `_ToolCallSection` blocks when the merged summary is active.

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add tests for compact summary labels and status derivation.

- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add a narrow-width overflow regression test around the app shell if practical.

Do not modify runtime models, API payloads, or backend code.

---

### Task 1: Add helper tests for compact turn activity summary labels

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify later: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Add failing tests near the existing tool display tests**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart` and insert these tests after `test('buildToolLineSummary displays read file target', ...)`:

```dart
  test('buildTurnActivitySummaryDisplay merges tools and changed files', () {
    final tools = [
      RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'edit-1',
        name: 'edit_file',
        input: '{"path":"lib/main.dart"}',
        output:
            '{"changedFiles":[{"path":"lib/main.dart","addedLines":5,"removedLines":1}],"status":"ok"}',
        isError: false,
        running: false,
      ),
    ];
    final summary = TurnToolSummary(
      changedFiles: const [
        DiffFileSummary(path: 'lib/main.dart', added: 5, removed: 1),
      ],
    );

    final display = buildTurnActivitySummaryDisplay(
      tools: tools,
      summary: summary,
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 2);
    expect(display.changedFileCount, 1);
    expect(display.added, 5);
    expect(display.removed, 1);
    expect(display.status, TurnActivityStatus.success);
    expect(display.collapsedLabel, '2 tools · 1 file changed · +5 -1 · success');
    expect(display.tools.map((tool) => tool.title), contains('read README.md'));
    expect(display.tools.map((tool) => tool.title), contains('edited main.dart'));
  });

  test('buildTurnActivitySummaryDisplay prefers running and failed status', () {
    final running = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'bash-running',
          name: 'bash',
          input: '{"command":"flutter test"}',
          output: '',
          isError: false,
          running: true,
        ),
        RuntimeTool(
          id: 'bash-failed',
          name: 'bash',
          input: '{"command":"false"}',
          output: '{"exitCode":1}',
          isError: true,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(running.status, TurnActivityStatus.running);
    expect(running.collapsedLabel, '2 tools · running');

    final failed = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'bash-failed',
          name: 'bash',
          input: '{"command":"false"}',
          output: '{"exitCode":1}',
          isError: true,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(failed.status, TurnActivityStatus.failed);
    expect(failed.collapsedLabel, '1 tool · failed');
  });

  test('buildTurnActivitySummaryDisplay handles file-only activity', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: const [],
      summary: const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/a.dart', added: 3, removed: 0),
          DiffFileSummary(path: 'lib/b.dart', added: 0, removed: 2),
        ],
      ),
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 0);
    expect(display.changedFileCount, 2);
    expect(display.status, TurnActivityStatus.none);
    expect(display.collapsedLabel, '2 files changed · +3 -2');
  });
```

- [ ] **Step 2: Run the helper tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --name "buildTurnActivitySummaryDisplay"
```

Expected: FAIL with compile errors such as `Undefined name 'TurnActivityStatus'` and `The function 'buildTurnActivitySummaryDisplay' isn't defined`.

- [ ] **Step 3: Commit the failing tests if your workflow allows red commits**

If the project accepts red TDD commits, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: cover compact turn activity summary labels"
```

If red commits are not allowed, skip this commit and include the tests in Task 2's green commit.

---

### Task 2: Implement compact turn activity display helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add helper types after `class ToolDisplayGroup`**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`, after `class ToolDisplayGroup`, insert:

```dart
enum TurnActivityStatus { none, running, failed, success }

class TurnActivityToolDisplay {
  const TurnActivityToolDisplay({
    required this.tool,
    required this.summary,
    required this.title,
    required this.meta,
    required this.statusText,
    required this.status,
    required this.details,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;
  final String title;
  final String meta;
  final String statusText;
  final TurnActivityStatus status;
  final List<ToolFriendlyDetail> details;
}

class TurnActivitySummaryDisplay {
  const TurnActivitySummaryDisplay({
    required this.tools,
    required this.changedFiles,
    required this.toolCount,
    required this.changedFileCount,
    required this.added,
    required this.removed,
    required this.status,
    required this.collapsedLabel,
  });

  final List<TurnActivityToolDisplay> tools;
  final List<DiffFileSummary> changedFiles;
  final int toolCount;
  final int changedFileCount;
  final int added;
  final int removed;
  final TurnActivityStatus status;
  final String collapsedLabel;

  bool get hasActivity => toolCount > 0 || changedFileCount > 0;
}
```

- [ ] **Step 2: Add summary builder helpers after `groupToolDisplayItems`**

In the same file, after `List<ToolDisplayGroup> groupToolDisplayItems(...)`, insert:

```dart
TurnActivitySummaryDisplay buildTurnActivitySummaryDisplay({
  required List<RuntimeTool> tools,
  required TurnToolSummary? summary,
}) {
  final toolDisplays = tools.map(_turnActivityToolDisplay).toList();
  final changedFiles = summary?.changedFiles ?? const <DiffFileSummary>[];
  final toolCount = tools.length;
  final changedFileCount = changedFiles.length;
  final added = summary?.added ?? 0;
  final removed = summary?.removed ?? 0;
  final status = _turnActivityStatus(tools);
  final collapsedLabel = _turnActivityCollapsedLabel(
    toolCount: toolCount,
    changedFileCount: changedFileCount,
    added: added,
    removed: removed,
    status: status,
  );
  return TurnActivitySummaryDisplay(
    tools: List<TurnActivityToolDisplay>.unmodifiable(toolDisplays),
    changedFiles: List<DiffFileSummary>.unmodifiable(changedFiles),
    toolCount: toolCount,
    changedFileCount: changedFileCount,
    added: added,
    removed: removed,
    status: status,
    collapsedLabel: collapsedLabel,
  );
}

TurnActivityToolDisplay _turnActivityToolDisplay(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final statusText = toolLineStatusText(tool);
  final status = tool.running
      ? TurnActivityStatus.running
      : toolLineFailed(tool)
          ? TurnActivityStatus.failed
          : toolLineSucceeded(tool)
              ? TurnActivityStatus.success
              : TurnActivityStatus.none;
  final details = buildToolFriendlyDetails(tool)
      .map((detail) => ToolFriendlyDetail(
            label: detail.label,
            value: previewText(detail.value, max: 220),
            isError: detail.isError,
          ))
      .where((detail) => detail.value.trim().isNotEmpty)
      .take(3)
      .toList();
  return TurnActivityToolDisplay(
    tool: tool,
    summary: summary,
    title: summary.title,
    meta: summary.meta,
    statusText: statusText,
    status: status,
    details: List<ToolFriendlyDetail>.unmodifiable(details),
  );
}

TurnActivityStatus _turnActivityStatus(List<RuntimeTool> tools) {
  if (tools.any((tool) => tool.running)) {
    return TurnActivityStatus.running;
  }
  if (tools.any(toolLineFailed)) {
    return TurnActivityStatus.failed;
  }
  if (tools.isNotEmpty && tools.every(toolLineSucceeded)) {
    return TurnActivityStatus.success;
  }
  return TurnActivityStatus.none;
}

String _turnActivityCollapsedLabel({
  required int toolCount,
  required int changedFileCount,
  required int added,
  required int removed,
  required TurnActivityStatus status,
}) {
  final parts = <String>[];
  if (toolCount > 0) {
    parts.add('$toolCount ${toolCount == 1 ? 'tool' : 'tools'}');
  }
  if (changedFileCount > 0) {
    parts.add(
      '$changedFileCount ${changedFileCount == 1 ? 'file changed' : 'files changed'}',
    );
  }
  if (added > 0 || removed > 0) {
    parts.add('+$added -$removed');
  }
  final statusLabel = turnActivityStatusLabel(status);
  if (statusLabel.isNotEmpty) {
    parts.add(statusLabel);
  }
  return parts.join(' · ');
}

String turnActivityStatusLabel(TurnActivityStatus status) {
  return switch (status) {
    TurnActivityStatus.running => 'running',
    TurnActivityStatus.failed => 'failed',
    TurnActivityStatus.success => 'success',
    TurnActivityStatus.none => '',
  };
}
```

- [ ] **Step 3: Run the new helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --name "buildTurnActivitySummaryDisplay"
```

Expected: PASS.

- [ ] **Step 4: Run all runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit helpers and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add compact turn activity summary helpers"
```

---

### Task 3: Route completed assistant turn tools into the merged activity summary

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a parameter to `_buildConversationElementWidgets`**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart`, update the function signature:

```dart
List<Widget> _buildConversationElementWidgets(
  List<ConversationElement> elements, {
  required Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk,
  required VoidCallback onStopTurn,
  required bool selectableText,
  required String workspacePath,
  required ValueChanged<String> onShowArtifactInReview,
  required ValueChanged<String> onOpenBrowserTarget,
  required Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact,
  required bool isLatestAssistant,
  required bool compactCompletedTools,
  String assistantText = '',
}) {
```

- [ ] **Step 2: Skip flushing completed-turn tools when compact mode is active**

Replace the existing `flushTools()` body with:

```dart
  void flushTools() {
    if (toolBuffer.isEmpty) {
      return;
    }
    if (compactCompletedTools) {
      toolBuffer.clear();
      return;
    }
    addGap();
    addAnimatedBlock(
      _ToolCallSection(
        tools: List<RuntimeTool>.unmodifiable(toolBuffer),
        showHeader: false,
        onStopRunningTool: onStopTurn,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
      'tools',
    );
    toolBuffer.clear();
  }
```

- [ ] **Step 3: Pass the new parameter from `_MessageView`**

In `_MessageView.build`, update the `_buildConversationElementWidgets(...)` call to include:

```dart
                compactCompletedTools: message.turnDone,
```

The call should keep existing parameters unchanged and pass `compactCompletedTools` before `assistantText`.

- [ ] **Step 4: Run analyzer to catch signature updates**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only existing unrelated warnings. If there are compile errors about missing `compactCompletedTools`, update every `_buildConversationElementWidgets` call with `compactCompletedTools: false` or `message.turnDone` as appropriate.

- [ ] **Step 5: Run existing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit routing change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
git commit -m "refactor: route completed tools to turn activity summary"
```

---

### Task 4: Add `_TurnActivitySummary` collapsed row and expanded friendly details

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`

- [ ] **Step 1: Replace `_TurnSummaryCard` rendering in `_MessageView`**

In `_MessageView.build`, find:

```dart
            if (turnSummary != null && turnSummary.hasChanges) ...[
              const SizedBox(height: 12),
              _TurnSummaryCard(
                summary: turnSummary,
                workspacePath: workspacePath,
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
              ),
            ],
```

Replace it with:

```dart
            if (message.turnDone || message.tools.isNotEmpty) ...[
              _TurnActivitySummarySlot(
                tools: message.tools.values.toList(),
                summary: turnSummary,
                workspacePath: workspacePath,
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
              ),
            ],
```

- [ ] **Step 2: Add `_TurnActivitySummarySlot` before `_TurnSummaryCard`**

Insert this widget before the existing `_TurnSummaryCard` class. Keeping `_TurnSummaryCard` temporarily is acceptable until the new widget is fully verified.

```dart
class _TurnActivitySummarySlot extends StatelessWidget {
  const _TurnActivitySummarySlot({
    required this.tools,
    required this.summary,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final List<RuntimeTool> tools;
  final TurnToolSummary? summary;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final display = buildTurnActivitySummaryDisplay(
      tools: tools,
      summary: summary,
    );
    if (!display.hasActivity) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(top: 10),
      child: _TurnActivitySummary(
        display: display,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
    );
  }
}
```

- [ ] **Step 3: Add `_TurnActivitySummary` after `_TurnActivitySummarySlot`**

Insert:

```dart
class _TurnActivitySummary extends StatefulWidget {
  const _TurnActivitySummary({
    required this.display,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivitySummaryDisplay display;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_TurnActivitySummary> createState() => _TurnActivitySummaryState();
}

class _TurnActivitySummaryState extends State<_TurnActivitySummary> {
  static const _maxExpandedFiles = 8;

  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final display = widget.display;
    final statusColor = switch (display.status) {
      TurnActivityStatus.running => _toolRunningText,
      TurnActivityStatus.failed => _red,
      TurnActivityStatus.success => _muted,
      TurnActivityStatus.none => _muted,
    };
    return AnimatedSize(
      duration: const Duration(milliseconds: 180),
      curve: Curves.easeOutCubic,
      alignment: Alignment.topCenter,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            borderRadius: BorderRadius.circular(6),
            onTap: () {
              setState(() {
                _expanded = !_expanded;
              });
            },
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
              child: Row(
                children: [
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    size: 16,
                    color: _muted,
                  ),
                  const SizedBox(width: 4),
                  Expanded(
                    child: Text(
                      display.collapsedLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: statusColor,
                        fontSize: _responsiveToolCallFontSize(context),
                        fontWeight: FontWeight.w400,
                        letterSpacing: 0,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          if (_expanded) ...[
            const SizedBox(height: 6),
            Padding(
              padding: const EdgeInsets.only(left: 22),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (final tool in display.tools) ...[
                    _TurnActivityToolDetailRow(
                      tool: tool,
                      workspacePath: widget.workspacePath,
                      onShowArtifactInReview: widget.onShowArtifactInReview,
                      onOpenBrowserTarget: widget.onOpenBrowserTarget,
                      onOpenArtifact: widget.onOpenArtifact,
                    ),
                    const SizedBox(height: 6),
                  ],
                  for (final file in display.changedFiles.take(_maxExpandedFiles))
                    _TurnActivityChangedFileRow(
                      file: file,
                      workspacePath: widget.workspacePath,
                      onShowArtifactInReview: widget.onShowArtifactInReview,
                      onOpenBrowserTarget: widget.onOpenBrowserTarget,
                      onOpenArtifact: widget.onOpenArtifact,
                    ),
                  if (display.changedFiles.length > _maxExpandedFiles)
                    Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: Text(
                        '+${display.changedFiles.length - _maxExpandedFiles} more files',
                        style: TextStyle(
                          color: _muted,
                          fontSize: _responsiveToolCallFontSize(context),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}
```

- [ ] **Step 4: Add `_TurnActivityToolDetailRow`**

Insert after `_TurnActivitySummary`:

```dart
class _TurnActivityToolDetailRow extends StatelessWidget {
  const _TurnActivityToolDetailRow({
    required this.tool,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivityToolDisplay tool;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final failed = tool.status == TurnActivityStatus.failed;
    final running = tool.status == TurnActivityStatus.running;
    final titleColor = failed
        ? _red
        : running
            ? _toolRunningText
            : _toolDoneText;
    final artifactLink = tool.summary.filePath.trim().isEmpty
        ? null
        : ArtifactFileLink.fromPath(tool.summary.filePath, workspacePath);
    final friendlyDetail = tool.details.isEmpty
        ? ''
        : '${tool.details.first.label}: ${tool.details.first.value}';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            _ToolIcon(tool: tool.tool, color: titleColor, size: 14),
            const SizedBox(width: 7),
            Expanded(
              child: artifactLink == null
                  ? Text(
                      tool.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: titleColor,
                        fontSize: _responsiveToolCallFontSize(context),
                        fontWeight: FontWeight.w400,
                      ),
                    )
                  : _InlineArtifactFileLink(
                      link: artifactLink,
                      onShowArtifactInReview: onShowArtifactInReview,
                      onOpenBrowserTarget: onOpenBrowserTarget,
                      onOpenArtifact: onOpenArtifact,
                      color: titleColor,
                      fontSize: _responsiveToolCallFontSize(context),
                    ),
            ),
            if (tool.statusText.isNotEmpty) ...[
              const SizedBox(width: 8),
              Text(
                tool.statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: failed ? _red : _muted,
                  fontSize: _responsiveToolCallFontSize(context),
                ),
              ),
            ] else if (tool.status == TurnActivityStatus.success) ...[
              const SizedBox(width: 8),
              const Icon(Icons.check_rounded, size: 14, color: _muted),
            ],
            if (tool.summary.added > 0) ...[
              const SizedBox(width: 6),
              _ToolDeltaChip(value: '+${tool.summary.added}', color: _green),
            ],
            if (tool.summary.removed > 0) ...[
              const SizedBox(width: 4),
              _ToolDeltaChip(value: '-${tool.summary.removed}', color: _red),
            ],
          ],
        ),
        if (friendlyDetail.isNotEmpty) ...[
          const SizedBox(height: 2),
          Padding(
            padding: const EdgeInsets.only(left: 21),
            child: Text(
              friendlyDetail,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: failed ? _red : _muted,
                fontSize: _responsiveToolCallDetailFontSize(context),
                height: 1.3,
              ),
            ),
          ),
        ],
        Padding(
          padding: const EdgeInsets.only(left: 21, top: 2),
          child: Wrap(
            spacing: 10,
            children: [
              InkWell(
                onTap: () => showToolFullDetailDialog(context, tool.tool),
                child: Text(
                  'Full detail',
                  style: TextStyle(
                    color: _muted,
                    fontSize: _responsiveToolCallFontSize(context) - 1,
                  ),
                ),
              ),
              InkWell(
                onTap: () => copyToolFullData(context, tool.tool),
                child: Text(
                  'Copy details',
                  style: TextStyle(
                    color: _muted,
                    fontSize: _responsiveToolCallFontSize(context) - 1,
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
```

- [ ] **Step 5: Add `_TurnActivityChangedFileRow`**

Insert after `_TurnActivityToolDetailRow`:

```dart
class _TurnActivityChangedFileRow extends StatelessWidget {
  const _TurnActivityChangedFileRow({
    required this.file,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        children: [
          const Icon(Icons.description_outlined, size: 13, color: _muted),
          const SizedBox(width: 8),
          Expanded(
            child: _InlineArtifactFileLink(
              link: ArtifactFileLink.fromPath(file.path, workspacePath),
              onShowArtifactInReview: onShowArtifactInReview,
              onOpenBrowserTarget: onOpenBrowserTarget,
              onOpenArtifact: onOpenArtifact,
              color: _muted,
              fontSize: _responsiveToolCallFontSize(context),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: TextStyle(
              color: _green,
              fontSize: _responsiveToolCallFontSize(context),
              fontWeight: FontWeight.w400,
            ),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: TextStyle(
              color: _red,
              fontSize: _responsiveToolCallFontSize(context),
              fontWeight: FontWeight.w400,
            ),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 6: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only existing unrelated warnings. Fix any compile errors in the new widgets before proceeding.

- [ ] **Step 7: Run relevant tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit merged activity widget**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
git commit -m "feat: show compact expandable turn activity"
```

---

### Task 5: Remove obsolete bordered/yellow turn summary path and harden overflow behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Remove `_TurnSummaryCard` if unused**

After Task 4, search for `_TurnSummaryCard`:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "_TurnSummaryCard|_TurnSummaryFileRow|_InlineSummaryStat|_SummaryPill" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
```

Expected: only class definitions remain, with no constructor calls.

If unused, delete these classes from `conversation.dart`:

- `_TurnSummaryCard`
- `_TurnSummaryFileRow`
- `_InlineSummaryStat`
- `_SummaryPill` if it has no other callers

Do not delete `_ToolDeltaChip`, `_CompactToolDetail`, or full-detail helpers.

- [ ] **Step 2: Add a widget overflow regression helper to `widget_test.dart`**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart`. Inside `void main() {`, before existing tests, add:

```dart
  bool isRenderFlexOverflow(Object exception) {
    final message = exception.toString();
    return message.contains('RenderFlex overflowed') ||
        message.contains('A RenderFlex overflowed');
  }
```

- [ ] **Step 3: Add a narrow app-shell regression test**

Append this test inside `main()`:

```dart
  testWidgets('conversation shell does not RenderFlex overflow on narrow widths',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final previousOnError = FlutterError.onError;
    final overflowErrors = <FlutterErrorDetails>[];
    FlutterError.onError = (details) {
      if (isRenderFlexOverflow(details.exception)) {
        overflowErrors.add(details);
      }
      previousOnError?.call(details);
    };
    addTearDown(() => FlutterError.onError = previousOnError);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    expect(
      overflowErrors,
      isEmpty,
      reason: 'Conversation activity rows must constrain text and avoid '
          'RenderFlex overflow on mobile-width layouts.',
    );
  });
```

- [ ] **Step 4: Run analyzer and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/widget_test.dart --name "conversation shell does not RenderFlex overflow on narrow widths"
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit cleanup and regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover compact turn activity overflow"
```

---

### Task 6: Final validation and visual sanity check

**Files:**
- No planned code changes unless validation finds a defect.

- [ ] **Step 1: Run the focused Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart test/scrollbar_regression_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing unrelated warnings. Any warning introduced by this work must be fixed.

- [ ] **Step 3: Inspect git diff for style requirements**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart
```

Confirm from the diff:

- collapsed turn activity is one line,
- no new border or filled card around the compact row,
- changed files are merged into the activity summary,
- expanded details use friendly summaries before full/raw detail actions,
- full detail/copy affordances remain available.

- [ ] **Step 4: Commit final fixes if needed**

If Step 1-3 required changes, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: polish compact turn activity display"
```

If no changes were needed, do not create an empty commit.

