# Friendly Agent Team Status UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the technical default agent team monitor in chat with a calm inline friendly summary and friendly-first details dialog.

**Architecture:** Keep the change localized to the Flutter workforce chat presentation. Add pure helper classes/functions in `conversation_workforce.dart` for friendly role/status/summary mapping, then replace the inline workforce block with a friendly summary card and dialog while disabling the fixed top monitor in normal chat. Preserve existing technical trace/detail rendering behind collapsed technical details.

**Tech Stack:** Flutter/Dart, existing `tastecode_ui` widget architecture, `flutter_test` widget tests.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
  - Add friendly role/status/summary presentation helpers.
  - Replace `_WorkforceProgressBlock` default rendering with `_FriendlyWorkforceSummaryCard`.
  - Add `_FriendlyWorkforceDetailsDialog`, `_FriendlyAgentDetailCard`, and `_AgentTechnicalDetailsSection`.
  - Reuse `_AgentConversationTrace`, `_agentIssueText`, `_agentActivityText`, `_workforceAgentLines`, and status-count helpers where practical.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Stop rendering `_WorkforceMonitorPanel` above the conversation for normal chat.
  - Keep `showFixedMonitor` false so latest assistant messages are not suppressing inline workforce status.
- Create: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`
  - Widget tests for role/status labels, no fixed monitor, details dialog, completed receipt, hidden technical details, and partial-data fallback.
- Reference only: `docs/AutoByTaste/specs/2026-05-21-friendly-agent-team-status-ui-design.md`
  - Source design spec.

---

### Task 1: Add failing tests for friendly inline workforce summary

**Files:**
- Create: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`
- Test: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Create the widget test file with shared workforce fixtures and first failing summary tests**

Create `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart` with this content:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeWorkforceAgent _agent({
  required String id,
  required String responsibility,
  required String status,
  String name = '',
  String activity = '',
  String error = '',
  String blocker = '',
  String resultSummary = '',
  String resultDetail = '',
  String provider = 'openai',
  String model = 'gpt-test',
  List<RuntimeWorkforceConversationLine> conversation = const [],
  List<RuntimeWorkforceConversationLine> fullConversation = const [],
}) {
  return RuntimeWorkforceAgent(
    agentId: id,
    name: name,
    status: status,
    activity: activity,
    responsibility: responsibility,
    model: model,
    provider: provider,
    workspaceMode: 'managed',
    error: error,
    blocker: blocker,
    derivedState: '',
    resultSummary: resultSummary,
    resultDetail: resultDetail,
    conversation: conversation,
    fullConversation: fullConversation,
  );
}

RuntimeWorkforce _workforce({
  required List<RuntimeWorkforceAgent> agents,
  String teamStatus = 'running',
  RuntimeWorkforceSummary? summary,
}) {
  return RuntimeWorkforce(
    source: 'test',
    teams: [
      RuntimeWorkforceTeam(
        teamId: 'team-1',
        name: 'Feature Team',
        status: teamStatus,
        taskCount: 1,
        agentCount: agents.length,
        summary: summary ?? RuntimeWorkforceSummary.fromAgents(agents),
        orchestration: RuntimeWorkforceOrchestration(
          status: teamStatus == 'completed' ? 'completed' : 'waiting',
          activity: '',
          resultSummary: '',
          resultFile: '',
          error: '',
          verificationStatus: '',
          mergedCount: 0,
          skippedCount: 0,
        ),
        agents: agents,
      ),
    ],
    agents: const [],
  );
}

ChatMessage _assistantWithWorkforce(RuntimeWorkforce workforce, {bool done = false}) {
  final message = ChatMessage.assistant(
    done ? 'Finished the requested work.' : 'I am coordinating the team.',
    turnDone: done,
  );
  message.workforce = workforce;
  if (done) {
    message.markTurnDone();
  }
  return message;
}

void main() {
  testWidgets('assistant message shows calm friendly workforce summary',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        agents: [
          _agent(
            id: 'builder-1',
            responsibility: 'implement',
            status: 'running',
            activity: 'Editing the app UI',
          ),
          _agent(id: 'tester-1', responsibility: 'qa', status: 'pending'),
          _agent(id: 'reviewer-1', responsibility: 'review', status: 'pending'),
          _agent(id: 'researcher-1', responsibility: 'research', status: 'pending'),
        ],
      ),
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Team is working'), findsOneWidget);
    expect(find.textContaining('4 agents'), findsOneWidget);
    expect(find.textContaining('1 working'), findsOneWidget);
    expect(find.textContaining('3 waiting'), findsOneWidget);
    expect(find.text('Builder'), findsOneWidget);
    expect(find.text('Working'), findsOneWidget);
    expect(find.text('Tester'), findsOneWidget);
    expect(find.text('Reviewer'), findsOneWidget);
    expect(find.text('Researcher'), findsOneWidget);
    expect(find.text('Waiting'), findsNWidgets(3));
    expect(find.text('View team details'), findsOneWidget);
    expect(find.text('Team agents'), findsNothing);
    expect(find.text('Feature Team'), findsNothing);
    expect(find.text('openai · gpt-test'), findsNothing);
  });

  testWidgets('completed workforce remains visible as compact receipt',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        teamStatus: 'completed',
        agents: [
          _agent(id: 'builder-1', responsibility: 'implement', status: 'completed'),
          _agent(id: 'tester-1', responsibility: 'qa', status: 'completed'),
        ],
      ),
      done: true,
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Team finished'), findsOneWidget);
    expect(find.textContaining('2 agents'), findsOneWidget);
    expect(find.textContaining('all done'), findsOneWidget);
    expect(find.text('Builder'), findsOneWidget);
    expect(find.text('Tester'), findsOneWidget);
    expect(find.text('Done'), findsNWidgets(2));
    expect(find.text('View team details'), findsOneWidget);
  });
}
```

- [ ] **Step 2: Run the new tests and verify they fail on the old UI**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: FAIL because `Team is working`, friendly role labels, and `View team details` do not exist yet, while the current implementation renders `Team agents`/technical monitor language.

- [ ] **Step 3: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover friendly workforce summary"
```

---

### Task 2: Add friendly workforce presentation helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
- Test: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Add helper types before `_WorkforceProgressBlock`**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`, immediately after `part of '../tastecode_ui.dart';`, add:

```dart
enum _FriendlyAgentStatus { working, waiting, done, needsHelp, unknown }

class _FriendlyWorkforceAgentDisplay {
  const _FriendlyWorkforceAgentDisplay({
    required this.line,
    required this.role,
    required this.status,
    required this.activity,
    required this.issue,
    required this.rawStatus,
  });

  final _WorkforceAgentLine line;
  final String role;
  final _FriendlyAgentStatus status;
  final String activity;
  final String issue;
  final String rawStatus;

  RuntimeWorkforceAgent get agent => line.agent;
}

class _FriendlyWorkforceSummary {
  const _FriendlyWorkforceSummary({
    required this.headline,
    required this.countText,
    required this.agents,
    required this.working,
    required this.waiting,
    required this.done,
    required this.needsHelp,
    required this.unknown,
    required this.total,
  });

  final String headline;
  final String countText;
  final List<_FriendlyWorkforceAgentDisplay> agents;
  final int working;
  final int waiting;
  final int done;
  final int needsHelp;
  final int unknown;
  final int total;

  bool get hasAttention => needsHelp > 0;
}
```

- [ ] **Step 2: Add mapping helpers after `_workforceMonitorRows`**

In the same file, after `_workforceMonitorRows`, add:

```dart
_FriendlyWorkforceSummary _friendlyWorkforceSummary(RuntimeWorkforce workforce) {
  final active = workforce.hasActiveAgents;
  final lines = _workforceAgentLines(workforce);
  final usedRoles = <String, int>{};
  final agents = <_FriendlyWorkforceAgentDisplay>[];

  for (final line in lines) {
    final baseRole = _friendlyWorkforceRole(line.agent.responsibility);
    final count = (usedRoles[baseRole] ?? 0) + 1;
    usedRoles[baseRole] = count;
    final role = count == 1 ? baseRole : '$baseRole $count';
    final issue = _agentIssueText(line.agent);
    agents.add(
      _FriendlyWorkforceAgentDisplay(
        line: line,
        role: role,
        status: _friendlyAgentStatus(
          line.agent.status,
          hasIssue: issue.isNotEmpty,
          teamActive: active,
        ),
        activity: _friendlyAgentActivity(line.agent),
        issue: issue,
        rawStatus: normalizeWorkforceStatus(line.agent.status),
      ),
    );
  }

  final working = agents.where((agent) => agent.status == _FriendlyAgentStatus.working).length;
  final waiting = agents.where((agent) => agent.status == _FriendlyAgentStatus.waiting).length;
  final done = agents.where((agent) => agent.status == _FriendlyAgentStatus.done).length;
  final needsHelp = agents.where((agent) => agent.status == _FriendlyAgentStatus.needsHelp).length;
  final unknown = agents.where((agent) => agent.status == _FriendlyAgentStatus.unknown).length;
  final total = math.max(workforce.totalAgents, agents.length);
  final headline = needsHelp > 0
      ? 'Team needs attention'
      : total > 0 && done >= total && working == 0 && waiting == 0 && active == false
          ? 'Team finished'
          : working > 0 || active
              ? 'Team is working'
              : waiting > 0
                  ? 'Team is getting ready'
                  : done > 0 && done >= total
                      ? 'Team finished'
                      : 'Team is getting ready';

  return _FriendlyWorkforceSummary(
    headline: headline,
    countText: _friendlyWorkforceCountText(
      total: total,
      working: working,
      waiting: waiting,
      done: done,
      needsHelp: needsHelp,
      unknown: unknown,
      hasAgentDetails: agents.isNotEmpty,
    ),
    agents: agents,
    working: working,
    waiting: waiting,
    done: done,
    needsHelp: needsHelp,
    unknown: unknown,
    total: total,
  );
}

String _friendlyWorkforceRole(String responsibility) {
  final normalized = responsibility.trim().toLowerCase().replaceAll('-', '_');
  if (normalized.isEmpty) {
    return 'Agent';
  }
  if (_containsAny(normalized, const ['implement', 'implementation', 'build', 'code', 'frontend', 'backend'])) {
    return 'Builder';
  }
  if (_containsAny(normalized, const ['qa', 'test', 'verify', 'validation'])) {
    return 'Tester';
  }
  if (_containsAny(normalized, const ['review', 'pr_review', 'security_review'])) {
    return 'Reviewer';
  }
  if (_containsAny(normalized, const ['research', 'analysis', 'discovery'])) {
    return 'Researcher';
  }
  if (_containsAny(normalized, const ['plan', 'architecture', 'design'])) {
    return 'Planner';
  }
  if (_containsAny(normalized, const ['docs', 'documentation'])) {
    return 'Writer';
  }
  if (_containsAny(normalized, const ['debug', 'fix'])) {
    return 'Debugger';
  }
  return 'Agent';
}

bool _containsAny(String value, List<String> needles) {
  return needles.any(value.contains);
}

_FriendlyAgentStatus _friendlyAgentStatus(
  String status, {
  required bool hasIssue,
  required bool teamActive,
}) {
  if (hasIssue) {
    return _FriendlyAgentStatus.needsHelp;
  }
  switch (normalizeWorkforceStatus(status)) {
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
      return _FriendlyAgentStatus.working;
    case 'queued':
    case 'pending':
    case 'waiting':
    case 'created':
    case 'recovering':
      return _FriendlyAgentStatus.waiting;
    case 'completed':
    case 'complete':
    case 'done':
      return _FriendlyAgentStatus.done;
    case 'failed':
    case 'error':
      return _FriendlyAgentStatus.needsHelp;
    case '':
      return teamActive ? _FriendlyAgentStatus.waiting : _FriendlyAgentStatus.unknown;
    default:
      return teamActive ? _FriendlyAgentStatus.waiting : _FriendlyAgentStatus.unknown;
  }
}

String _friendlyStatusLabel(_FriendlyAgentStatus status) {
  switch (status) {
    case _FriendlyAgentStatus.working:
      return 'Working';
    case _FriendlyAgentStatus.waiting:
      return 'Waiting';
    case _FriendlyAgentStatus.done:
      return 'Done';
    case _FriendlyAgentStatus.needsHelp:
      return 'Needs help';
    case _FriendlyAgentStatus.unknown:
      return 'Unknown';
  }
}

String _friendlyAgentActivity(RuntimeWorkforceAgent agent) {
  final issue = _agentIssueText(agent);
  if (issue.isNotEmpty) {
    return 'Hit a problem';
  }
  final detail = _agentActivityText(agent).replaceAll(RegExp(r'\s+'), ' ').trim();
  return previewText(detail, max: 96);
}

String _friendlyWorkforceCountText({
  required int total,
  required int working,
  required int waiting,
  required int done,
  required int needsHelp,
  required int unknown,
  required bool hasAgentDetails,
}) {
  final parts = <String>['$total agent${total == 1 ? '' : 's'}'];
  if (!hasAgentDetails && total > 0) {
    parts.add('status details loading');
    return parts.join(' · ');
  }
  if (needsHelp > 0) {
    parts.add('$needsHelp needs help');
  }
  if (working > 0) {
    parts.add('$working working');
  }
  if (waiting > 0) {
    parts.add('$waiting waiting');
  }
  if (done > 0 && done == total && needsHelp == 0 && working == 0 && waiting == 0 && unknown == 0) {
    parts.add('all done');
  } else if (done > 0) {
    parts.add('$done done');
  }
  if (unknown > 0) {
    parts.add('$unknown unknown');
  }
  return parts.join(' · ');
}
```

- [ ] **Step 3: Run `dart format` on modified files**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
```

Expected: formatter updates or reports both files formatted.

- [ ] **Step 4: Run the summary tests and verify they still fail for missing widgets, not helper syntax**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: FAIL because `_WorkforceProgressBlock` still renders the old UI, but there are no Dart analysis/compile errors.

- [ ] **Step 5: Commit helper implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add friendly workforce display mapping"
```

---

### Task 3: Render friendly inline summary card

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
- Test: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Replace `_WorkforceProgressBlock.build` body with friendly summary card**

In `_WorkforceProgressBlockState.build`, replace the existing body with:

```dart
  @override
  Widget build(BuildContext context) {
    return _FriendlyWorkforceSummaryCard(workforce: widget.workforce);
  }
```

- [ ] **Step 2: Add `_FriendlyWorkforceSummaryCard` and chip widgets before `_WorkforceTeamLine`**

Add this code before `class _WorkforceTeamLine`:

```dart
class _FriendlyWorkforceSummaryCard extends StatelessWidget {
  const _FriendlyWorkforceSummaryCard({required this.workforce});

  final RuntimeWorkforce workforce;

  @override
  Widget build(BuildContext context) {
    final summary = _friendlyWorkforceSummary(workforce);
    final borderColor = summary.hasAttention
        ? tcRed.withValues(alpha: 0.32)
        : summary.working > 0
            ? tcBlue.withValues(alpha: 0.24)
            : context.tcPalette.line.withValues(alpha: 0.82);
    final iconColor = summary.hasAttention
        ? tcRed
        : summary.working > 0 || summary.waiting > 0
            ? tcBlue
            : tcGreen;
    return Semantics(
      container: true,
      label: '${summary.headline}, ${summary.countText}',
      child: Container(
        key: const ValueKey('friendly-workforce-summary-card'),
        width: double.infinity,
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: context.tcPalette.surface.withValues(alpha: 0.82),
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: borderColor),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.groups_2_outlined, size: 17, color: iconColor),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    summary.headline,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 5),
            Text(
              summary.countText,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
            if (summary.agents.isNotEmpty) ...[
              const SizedBox(height: 9),
              Wrap(
                spacing: 7,
                runSpacing: 7,
                children: [
                  for (final agent in summary.agents.take(6))
                    _FriendlyAgentStatusChip(agent: agent),
                  if (summary.agents.length > 6)
                    _FriendlyMoreAgentsChip(count: summary.agents.length - 6),
                ],
              ),
            ],
            const SizedBox(height: 10),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                key: const ValueKey('friendly-workforce-details-button'),
                onPressed: () => _showFriendlyWorkforceDetailsDialog(context, workforce),
                icon: const Icon(Icons.open_in_new_rounded, size: 14),
                label: const Text('View team details'),
                style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _FriendlyAgentStatusChip extends StatelessWidget {
  const _FriendlyAgentStatusChip({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(agent.status);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.24)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _FriendlyStatusDot(status: agent.status),
          const SizedBox(width: 6),
          Text(
            agent.role,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 11,
              fontWeight: FontWeight.w800,
            ),
          ),
          const SizedBox(width: 5),
          Text(
            _friendlyStatusLabel(agent.status),
            style: TextStyle(color: color, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _FriendlyMoreAgentsChip extends StatelessWidget {
  const _FriendlyMoreAgentsChip({required this.count});

  final int count;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Text(
        '+$count more',
        style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
      ),
    );
  }
}

class _FriendlyStatusDot extends StatelessWidget {
  const _FriendlyStatusDot({required this.status});

  final _FriendlyAgentStatus status;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(status);
    if (status == _FriendlyAgentStatus.working) {
      return _WorkingPulse(size: 10, color: color);
    }
    return Container(
      width: 7,
      height: 7,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
  }
}

Color _friendlyStatusColor(_FriendlyAgentStatus status) {
  switch (status) {
    case _FriendlyAgentStatus.working:
      return tcBlue;
    case _FriendlyAgentStatus.waiting:
      return tcYellow;
    case _FriendlyAgentStatus.done:
      return tcGreen;
    case _FriendlyAgentStatus.needsHelp:
      return tcRed;
    case _FriendlyAgentStatus.unknown:
      return tcMuted;
  }
}
```

- [ ] **Step 3: Add an interim dialog function that preserves compile**

Add this function below the chip widgets:

```dart
Future<void> _showFriendlyWorkforceDetailsDialog(
  BuildContext context,
  RuntimeWorkforce workforce,
) {
  return showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      title: const Text('Team details'),
      content: Text(_friendlyWorkforceSummary(workforce).countText),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Close'),
        ),
      ],
    ),
  );
}
```

This interim function is replaced in Task 5.

- [ ] **Step 4: Format and run the summary tests**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: The first two tests PASS.

- [ ] **Step 5: Commit the inline summary card**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): show friendly workforce summary in chat"
```

---

### Task 4: Disable fixed top workforce monitor in conversation surface

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Add an integration-style widget test for no fixed monitor**

Append this test inside `main()` in `friendly_workforce_status_ui_test.dart`:

```dart
  testWidgets('active workforce is not shown as fixed top monitor',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        agents: [
          _agent(id: 'builder-1', responsibility: 'implement', status: 'running'),
        ],
      ),
    );

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: TasteCodeConversationSurfaceTestHarness(
            messages: [message],
            activeWorkforce: message.workforce,
            activeWorkforceRunning: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('friendly-workforce-summary-card')), findsOneWidget);
    expect(find.text('Team is working'), findsOneWidget);
    expect(find.text('Team agents'), findsNothing);
  });
```

- [ ] **Step 2: Add a test harness if one does not already exist**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, after `_TasteCodeConversationSurface`, add this visible-for-testing wrapper:

```dart
@visibleForTesting
class TasteCodeConversationSurfaceTestHarness extends StatelessWidget {
  TasteCodeConversationSurfaceTestHarness({
    super.key,
    required this.messages,
    this.activeWorkforce,
    this.activeWorkforceRunning = false,
  }) : revision = ValueNotifier<int>(0);

  final List<ChatMessage> messages;
  final RuntimeWorkforce? activeWorkforce;
  final bool activeWorkforceRunning;
  final ValueNotifier<int> revision;

  @override
  Widget build(BuildContext context) {
    return _TasteCodeConversationSurface(
      hydrationError: null,
      hydrating: false,
      messages: messages,
      revision: revision,
      activeWorkforce: activeWorkforce,
      activeWorkforceRunning: activeWorkforceRunning,
      scrollController: ScrollController(),
      workspacePath: '',
      runtimeBaseUrl: '',
      onAnswerAsk: (_, __) async {},
      onStopTurn: () {},
      onRightPanelCommand: (_) {},
      onOpenArtifact: (_, __) async {},
      turnChangeControlsForMessage: (_) => null,
    );
  }
}
```

- [ ] **Step 3: Run the new test and verify it fails before disabling the fixed monitor**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: FAIL because `_TasteCodeConversationSurface` still suppresses inline workforce while rendering the fixed monitor.

- [ ] **Step 4: Disable fixed monitor rendering in `_TasteCodeConversationSurface`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, replace:

```dart
          final monitor = activeWorkforce;
          final showFixedMonitor = monitor != null &&
              !monitor.isEmpty &&
              (activeWorkforceRunning || monitor.hasActiveAgents);
```

with:

```dart
          final showFixedMonitor = false;
```

Leave the existing `if (showFixedMonitor) _WorkforceMonitorPanel(...)` block in place for now. Because the condition is false, the fixed monitor will not render and inline workforce will not be suppressed.

- [ ] **Step 5: Format and run the workforce tests**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit fixed monitor behavior change**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): keep team status inline in chat"
```

---

### Task 5: Implement friendly-first details dialog with hidden technical details

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
- Modify: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Add failing dialog test**

Append this test inside `main()` in `friendly_workforce_status_ui_test.dart`:

```dart
  testWidgets('details dialog shows friendly cards before technical details',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        agents: [
          _agent(
            id: 'builder-1',
            responsibility: 'implement',
            status: 'running',
            activity: 'Editing the app UI',
            resultDetail: 'RAW_RESULT_DETAIL should be hidden initially',
            conversation: const [
              RuntimeWorkforceConversationLine(
                role: 'assistant',
                text: 'RAW_CONVERSATION_TRACE should be hidden initially',
              ),
            ],
          ),
          _agent(
            id: 'tester-1',
            responsibility: 'qa',
            status: 'failed',
            error: 'RAW_ERROR_TEXT should be hidden initially',
          ),
        ],
      ),
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    await tester.tap(find.text('View team details'));
    await tester.pumpAndSettle();

    expect(find.text('Team details'), findsOneWidget);
    expect(find.text('Builder'), findsWidgets);
    expect(find.text('Tester'), findsWidgets);
    expect(find.text('Working'), findsWidgets);
    expect(find.text('Needs help'), findsWidgets);
    expect(find.textContaining('Editing the app UI'), findsOneWidget);
    expect(find.textContaining('Hit a problem'), findsOneWidget);
    expect(find.text('Technical details'), findsNWidgets(2));
    expect(find.textContaining('RAW_RESULT_DETAIL'), findsNothing);
    expect(find.textContaining('RAW_CONVERSATION_TRACE'), findsNothing);
    expect(find.textContaining('RAW_ERROR_TEXT'), findsNothing);

    await tester.tap(find.text('Technical details').first);
    await tester.pumpAndSettle();

    expect(find.textContaining('RAW_RESULT_DETAIL'), findsOneWidget);
    expect(find.textContaining('RAW_CONVERSATION_TRACE'), findsOneWidget);
  });
```

- [ ] **Step 2: Replace temporary `_showFriendlyWorkforceDetailsDialog` with full dialog**

Replace the temporary function from Task 3 with:

```dart
Future<void> _showFriendlyWorkforceDetailsDialog(
  BuildContext context,
  RuntimeWorkforce workforce,
) {
  final summary = _friendlyWorkforceSummary(workforce);
  return showDialog<void>(
    context: context,
    builder: (context) => _FriendlyWorkforceDetailsDialog(
      workforce: workforce,
      summary: summary,
    ),
  );
}
```

- [ ] **Step 3: Add dialog and detail card widgets below `_showFriendlyWorkforceDetailsDialog`**

Add:

```dart
class _FriendlyWorkforceDetailsDialog extends StatelessWidget {
  const _FriendlyWorkforceDetailsDialog({
    required this.workforce,
    required this.summary,
  });

  final RuntimeWorkforce workforce;
  final _FriendlyWorkforceSummary summary;

  @override
  Widget build(BuildContext context) {
    final width = math.min(MediaQuery.of(context).size.width * 0.92, 820.0);
    final height = math.min(MediaQuery.of(context).size.height * 0.86, 700.0);
    return Dialog(
      backgroundColor: context.tcPalette.surface,
      insetPadding: const EdgeInsets.all(18),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
      child: SizedBox(
        width: width,
        height: height,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(18, 16, 10, 12),
              child: Row(
                children: [
                  Icon(
                    Icons.groups_2_outlined,
                    color: summary.hasAttention ? tcRed : tcBlue,
                    size: 20,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'Team details',
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 16,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                        const SizedBox(height: 3),
                        Text(
                          '${summary.headline} · ${summary.countText}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: 'Close',
                    onPressed: () => Navigator.of(context).maybePop(),
                    icon: Icon(Icons.close, color: context.tcPalette.muted, size: 18),
                  ),
                ],
              ),
            ),
            Divider(height: 1, color: context.tcPalette.line),
            Expanded(
              child: summary.agents.isEmpty
                  ? Center(
                      child: Text(
                        'Agent status details are still loading.',
                        style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
                      ),
                    )
                  : ListView.builder(
                      padding: const EdgeInsets.fromLTRB(18, 14, 18, 18),
                      itemCount: summary.agents.length,
                      itemBuilder: (context, index) {
                        return _FriendlyAgentDetailCard(agent: summary.agents[index]);
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _FriendlyAgentDetailCard extends StatelessWidget {
  const _FriendlyAgentDetailCard({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(agent.status);
    final activity = agent.issue.isNotEmpty ? 'Hit a problem' : agent.activity;
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: color.withValues(alpha: 0.28)),
        color: color.withValues(alpha: 0.06),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              _FriendlyStatusDot(status: agent.status),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  agent.role,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 14,
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ),
              Text(
                _friendlyStatusLabel(agent.status),
                style: TextStyle(
                  color: color,
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ],
          ),
          if (activity.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              activity,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
          const SizedBox(height: 8),
          _AgentTechnicalDetailsSection(agent: agent),
        ],
      ),
    );
  }
}
```

- [ ] **Step 4: Add collapsed technical details widget below `_FriendlyAgentDetailCard`**

Add:

```dart
class _AgentTechnicalDetailsSection extends StatefulWidget {
  const _AgentTechnicalDetailsSection({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  State<_AgentTechnicalDetailsSection> createState() => _AgentTechnicalDetailsSectionState();
}

class _AgentTechnicalDetailsSectionState extends State<_AgentTechnicalDetailsSection> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final agent = widget.agent.agent;
    final line = widget.agent.line;
    final route = [agent.provider, agent.model].where((value) => value.trim().isNotEmpty).join(' · ');
    final conversation = agent.detailConversation;
    final result = agent.detailResult.trim();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        TextButton.icon(
          onPressed: () => setState(() => _expanded = !_expanded),
          icon: Icon(_expanded ? Icons.expand_less : Icons.expand_more, size: 16),
          label: const Text('Technical details'),
          style: TextButton.styleFrom(
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
          ),
        ),
        if (_expanded) ...[
          const SizedBox(height: 6),
          _TechnicalDetailText('Agent', agent.displayName),
          _TechnicalDetailText('Agent ID', agent.agentId),
          _TechnicalDetailText('Team', line.teamName),
          _TechnicalDetailText('Responsibility', agent.responsibility),
          _TechnicalDetailText('Raw status', widget.agent.rawStatus),
          _TechnicalDetailText('Route', route),
          _TechnicalDetailText('Current activity', agent.activity),
          _TechnicalDetailText('Issue', widget.agent.issue, color: tcRed),
          if (result.isNotEmpty) ...[
            const SizedBox(height: 8),
            _AgentDetailSection(
              title: 'Result',
              child: SelectableText(
                result,
                style: const TextStyle(color: tcTerminalText, fontSize: 12, height: 1.35),
              ),
            ),
          ],
          if (conversation.isNotEmpty) ...[
            const SizedBox(height: 8),
            _AgentDetailSection(
              title: 'Full activity',
              child: _AgentConversationTrace(lines: conversation, compact: false),
            ),
          ],
        ],
      ],
    );
  }
}

class _TechnicalDetailText extends StatelessWidget {
  const _TechnicalDetailText(this.label, this.value, {this.color});

  final String label;
  final String value;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: SelectableText(
        '$label: $trimmed',
        style: TextStyle(
          color: color ?? context.tcPalette.muted,
          fontSize: 11,
          height: 1.25,
        ),
      ),
    );
  }
}
```

- [ ] **Step 5: Format and run the details tests**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit details dialog**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add friendly workforce details dialog"
```

---

### Task 6: Cover partial-data fallback and full regression run

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`
- Test: `clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart`

- [ ] **Step 1: Add partial-data fallback test**

Append this test inside `main()` in `friendly_workforce_status_ui_test.dart`:

```dart
  testWidgets('team counts render safely while agent details load',
      (tester) async {
    final workforce = RuntimeWorkforce(
      source: 'test',
      teams: [
        RuntimeWorkforceTeam(
          teamId: 'team-1',
          name: 'Feature Team',
          status: 'running',
          taskCount: 1,
          agentCount: 4,
          summary: RuntimeWorkforceSummary(
            running: 1,
            completed: 0,
            failed: 0,
            unknown: 3,
          ),
          orchestration: RuntimeWorkforceOrchestration(
            status: 'waiting',
            activity: '',
            resultSummary: '',
            resultFile: '',
            error: '',
            verificationStatus: '',
            mergedCount: 0,
            skippedCount: 0,
          ),
          agents: const [],
        ),
      ],
      agents: const [],
    );
    final message = _assistantWithWorkforce(workforce);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Team is working'), findsOneWidget);
    expect(find.textContaining('4 agents'), findsOneWidget);
    expect(find.textContaining('status details loading'), findsOneWidget);
    expect(find.text('View team details'), findsOneWidget);
  });
```

- [ ] **Step 2: Update `_friendlyWorkforceSummary` to use team summary counts when agent rows are missing**

If the partial-data test fails because `working/waiting/done` counts are all zero, update `_friendlyWorkforceSummary` count calculation so that when `agents.isEmpty`, it derives counts from team summaries:

```dart
  var working = agents.where((agent) => agent.status == _FriendlyAgentStatus.working).length;
  var waiting = agents.where((agent) => agent.status == _FriendlyAgentStatus.waiting).length;
  var done = agents.where((agent) => agent.status == _FriendlyAgentStatus.done).length;
  var needsHelp = agents.where((agent) => agent.status == _FriendlyAgentStatus.needsHelp).length;
  var unknown = agents.where((agent) => agent.status == _FriendlyAgentStatus.unknown).length;
  final total = math.max(workforce.totalAgents, agents.length);
  if (agents.isEmpty) {
    working = 0;
    waiting = 0;
    done = 0;
    needsHelp = 0;
    unknown = 0;
    for (final team in workforce.teams) {
      working += team.summary.running;
      done += team.summary.completed;
      needsHelp += team.summary.failed;
      unknown += team.summary.unknown;
    }
    if (active && working == 0 && total > 0) {
      working = 1;
      unknown = math.max(0, unknown - 1);
    }
  }
```

Use this block in place of the existing `final working`, `final waiting`, `final done`, `final needsHelp`, `final unknown`, `final total` declarations from Task 2.

- [ ] **Step 3: Format and run focused tests**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/friendly_workforce_status_ui_test.dart
```

Expected: PASS.

- [ ] **Step 4: Run related existing tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Run Flutter analyzer or full Flutter test suite if time permits**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analysis issues. If the repo has existing unrelated analyzer issues, record them and run the focused tests from Steps 3 and 4 as the acceptance signal.

- [ ] **Step 6: Commit final test coverage and fallback behavior**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/friendly_workforce_status_ui_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover friendly workforce fallback states"
```

---

## Plan Self-Review

- Spec coverage: The plan covers the inline friendly summary, hidden fixed monitor, friendly role/status mapping, completed receipt, friendly-first details dialog, hidden technical details, fallback count-only summary, accessibility semantics, and widget tests.
- Wording scan: No undecided-marker or vague implementation-only steps are intentionally left. Each code-changing task includes exact files, code snippets, commands, and expected outcomes.
- Type consistency: Test fixtures use existing exported classes from `package:tastecode_ui/main.dart`. Helper/widget names introduced in earlier tasks are reused consistently in later tasks.
