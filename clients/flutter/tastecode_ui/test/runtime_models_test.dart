import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  test('summarizeToolInput extracts file paths from JSON input', () {
    expect(summarizeToolInput('{"path":"lib/main.dart"}'), 'lib/main.dart');
    expect(summarizeToolInput('{"filePath":"lib/app.dart"}'), 'lib/app.dart');
  });

  test('context progress clamps and formats token counts', () {
    expect(contextProgressPercent(used: 300000, max: 256000), 1.0);
    expect(contextProgressPercent(used: 128000, max: 256000), 0.5);
    expect(formatContextTokens(256000), '256k');
    expect(formatContextTokens(1250000), '1.3m');
  });

  test('RuntimeEvent parses streamed text events', () {
    final event = RuntimeEvent.fromJson({
      'type': 'text',
      'text': 'hello',
    });
    expect(event.type, 'text');
    expect(event.text, 'hello');
  });

  test('RuntimeLogSnapshot parses developer log payload', () {
    final snapshot = RuntimeLogSnapshot.fromJson({
      'sources': [
        {'kind': 'process', 'path': '/tmp/tastecode.jsonl', 'exists': true}
      ],
      'lines': [
        {
          'kind': 'process',
          'source': '/tmp/tastecode.jsonl',
          'timestamp': '2026-05-05T10:00:00Z',
          'level': 'ERROR',
          'message': 'tool.failed',
          'line': '{"msg":"tool.failed"}'
        }
      ],
    });

    expect(snapshot.sources.single.exists, isTrue);
    expect(snapshot.lines.single.level, 'ERROR');
    expect(logLevelColor('ERROR'), isNot(logLevelColor('INFO')));
    expect(compactLogTimestamp('2026-05-05T10:00:00Z'), isNotEmpty);
  });

  test('RuntimeLogSnapshot handles unavailable developer log endpoint', () {
    final snapshot = RuntimeLogSnapshot.endpointUnavailable();

    expect(snapshot.sources, isEmpty);
    expect(snapshot.lines, isEmpty);
    expect(isDeveloperLogsEndpointUnavailable(snapshot.error), isTrue);
    expect(isDeveloperLogsEndpointUnavailable('HTTP 404: 404 page not found'),
        isTrue);
  });

  test('ChatMessage preserves conversation element order', () {
    final message = ChatMessage.assistant('', turnDone: false);
    final tool = RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    );

    message.appendText('First answer.\n');
    message.upsertTool(tool);
    message.appendText('Second answer.');
    message.appendAsk(RuntimeAsk(
      id: 'ask-1',
      question: 'Pick one',
      options: const ['A', 'B'],
      multiple: false,
    ));
    message.upsertTool(RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '{"content":"done"}',
      isError: false,
      running: false,
    ));

    expect(
      message.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.text,
        ConversationElementKind.tool,
        ConversationElementKind.text,
        ConversationElementKind.ask,
      ],
    );
    expect(message.displayElements[1].tool?.running, isFalse);
    expect(message.text, 'First answer.\nSecond answer.');
  });

  test('parseDiffFileSummaries groups additions and removals by file', () {
    final files = parseDiffFileSummaries('''
diff --git a/lib/main.dart b/lib/main.dart
--- a/lib/main.dart
+++ b/lib/main.dart
@@ -1 +1,2 @@
-old
+new
+more
diff --git a/test/app_test.dart b/test/app_test.dart
--- a/test/app_test.dart
+++ b/test/app_test.dart
@@ -3 +3 @@
+added
''');

    expect(files, hasLength(2));
    expect(files.first.path, 'lib/main.dart');
    expect(files.first.added, 2);
    expect(files.first.removed, 1);
    expect(files.last.path, 'test/app_test.dart');
    expect(files.last.added, 1);
    expect(files.last.removed, 0);
  });

  test('extractTodoListItems reads plan tool input', () {
    final todos = extractTodoListItems([
      RuntimeTool(
        id: '1',
        name: 'update_plan',
        input:
            '{"plan":[{"step":"Wire tool rows","status":"completed"},{"step":"Show todo popup","status":"in_progress"}]}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(todos, hasLength(2));
    expect(todos.first.content, 'Wire tool rows');
    expect(todos.first.status, TodoStatus.completed);
    expect(todos.last.status, TodoStatus.inProgress);
  });

  test('extractTodoListItems prefers latest todo_write newTodos', () {
    final todos = extractTodoListItems([
      RuntimeTool(
        id: 'latest',
        name: 'todo_write',
        input:
            '{"todos":[{"content":"Wire popup","activeForm":"Wiring popup","status":"pending"}]}',
        output:
            '{"oldTodos":[{"content":"Old task","status":"in_progress"}],"newTodos":[{"content":"Wire popup","activeForm":"Wiring popup","status":"in_progress"},{"content":"Run tests","status":"pending"}]}',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'older',
        name: 'update_plan',
        input: '{"plan":[{"step":"Old task","status":"in_progress"}]}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(todos, hasLength(2));
    expect(todos.first.content, 'Wire popup');
    expect(todos.first.status, TodoStatus.inProgress);
    expect(todos.last.content, 'Run tests');
  });

  test('buildTodoProgress computes sidebar progress', () {
    final progress = buildTodoProgress([
      const TodoListItem(content: 'Done', status: TodoStatus.completed),
      const TodoListItem(content: 'Active', status: TodoStatus.inProgress),
      const TodoListItem(content: 'Pending', status: TodoStatus.pending),
    ]);

    expect(progress.total, 3);
    expect(progress.completed, 1);
    expect(progress.inProgress, 1);
    expect(progress.pending, 1);
    expect(progress.percent, closeTo(1 / 3, 0.001));
  });

  test('activeTodoPopupTodos only shows active incomplete turn todos', () {
    final liveTodos = activeTodoPopupTodos(
      const [
        TodoListItem(content: 'Done', status: TodoStatus.completed),
        TodoListItem(content: 'Active', status: TodoStatus.inProgress),
      ],
      turnActive: true,
    );

    expect(liveTodos, hasLength(2));
    expect(
      activeTodoPopupTodos(liveTodos, turnActive: false),
      isEmpty,
    );
    expect(
      activeTodoPopupTodos(
        const [TodoListItem(content: 'Done', status: TodoStatus.completed)],
        turnActive: true,
      ),
      hasLength(1),
    );
  });

  test('TodoListItem parses persisted tastecode todo JSON', () {
    final todo = TodoListItem.fromJson({
      'content': 'Wire right sidebar',
      'activeForm': 'Wiring right sidebar',
      'status': 'in-progress',
    });

    expect(todo.content, 'Wire right sidebar');
    expect(todo.activeForm, 'Wiring right sidebar');
    expect(todo.status, TodoStatus.inProgress);
  });

  test('PluginSummaryItem parses plugin manager payload', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'gsd@bundled',
      'name': 'gsd',
      'version': '1.0.0',
      'description': 'planning plugin',
      'kind': 'bundled',
      'enabled': true,
      'state': 'validated',
      'toolCount': 2,
      'root': '/plugins/gsd',
    });

    expect(plugin.id, 'gsd@bundled');
    expect(plugin.name, 'gsd');
    expect(plugin.enabled, isTrue);
    expect(plugin.toolCount, 2);
  });

  test('mergeTodoLists overlays transient updates on persisted todos', () {
    final merged = mergeTodoLists(
      const [
        TodoListItem(content: 'Wire sidebar', status: TodoStatus.pending),
        TodoListItem(content: 'Run tests', status: TodoStatus.pending),
      ],
      const [
        TodoListItem(content: 'Wire sidebar', status: TodoStatus.completed),
      ],
    );

    expect(merged, hasLength(2));
    expect(merged.first.content, 'Wire sidebar');
    expect(merged.first.status, TodoStatus.completed);
  });

  test('toolTitle simplifies file tools', () {
    final tool = RuntimeTool(
      id: '2',
      name: 'edit_file',
      input: '{"filePath":"clients/flutter/tastecode_ui/lib/main.dart"}',
      output: '',
      isError: false,
      running: false,
    );

    expect(toolTitle(tool), 'edit main.dart');
  });

  test('buildToolLineSummary displays read file target', () {
    final tool = RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"filePath":"docs/README.md"}',
      output: '',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'read README.md');
    expect(summary.meta, isEmpty);
    expect(summary.filePath, 'docs/README.md');
  });

  test('groupToolDisplayItems keeps execution and file changes independent',
      () {
    final groups = groupToolDisplayItems([
      RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'grep-1',
        name: 'grep_search',
        input: '{"pattern":"TODO"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'bash-1',
        name: 'bash',
        input: '{"command":"go test ./..."}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'run-1',
        name: 'run_command',
        input: '{"command":"npm test"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'edit-1',
        name: 'edit_file',
        input: '{"path":"lib/main.dart"}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(groups, hasLength(4));
    expect(groups.first.exploring, isTrue);
    expect(groups.first.tools, hasLength(2));
    expect(explorationToolLabel(groups.first.tools.first), 'read README.md');
    expect(explorationToolLabel(groups.first.tools[1]), 'search TODO');
    expect(groups[1].independent, isTrue);
    expect(groups[1].tools.single.name, 'bash');
    expect(groups[2].independent, isTrue);
    expect(groups[2].tools.single.name, 'run_command');
    expect(groups.last.independent, isTrue);
    expect(groups.last.tools.single.name, 'edit_file');
  });

  test('create file tools render as independent changes', () {
    final tool = RuntimeTool(
      id: 'create-1',
      name: 'create_file',
      input: '{"path":"lib/app.dart","content":"void main() {}\\n"}',
      output: '{}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(isFileChangeTool(tool), isTrue);
    expect(summary.title, 'created app.dart');
    expect(summary.added, 1);
  });

  test('patch tools render as independent file changes', () {
    final tool = RuntimeTool(
      id: 'patch-1',
      name: 'apply_patch',
      input:
          '*** Begin Patch\n*** Update File: lib/main.dart\n@@\n-old\n+new\n*** End Patch',
      output: '',
      isError: false,
      running: true,
    );

    final groups = groupToolDisplayItems([tool]);
    final summary = buildToolLineSummary(tool);
    expect(groups.single.independent, isTrue);
    expect(summary.title, 'edited main.dart');
  });

  test('buildToolLineSummary counts structured file changes', () {
    final tool = RuntimeTool(
      id: '3',
      name: 'edit_file',
      input: '{"path":"lib/main.dart"}',
      output:
          '{"filePath":"lib/main.dart","structuredPatch":[{"lines":[" keep","-old","+new","+more"]}]}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'edited main.dart');
    expect(summary.filePath, 'lib/main.dart');
    expect(summary.added, 2);
    expect(summary.removed, 1);
  });

  test('toolOutputPreview avoids raw JSON in compact detail', () {
    final tool = RuntimeTool(
      id: 'generic-1',
      name: 'unknown_tool',
      input: '{}',
      output:
          '{"status":"ok","items":[{"id":1},{"id":2}],"metadata":{"source":"test"}}',
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);
    expect(preview, contains('status ok'));
    expect(preview, contains('items 2 items'));
    expect(preview, isNot(contains('{')));
    expect(preview, isNot(contains('"status"')));
  });

  test('composePromptWithAttachments appends local file references', () {
    final prompt = composePromptWithAttachments('Review this', [
      ChatAttachment.fromPath('/tmp/screenshot.png'),
      ChatAttachment.fromPath('/tmp/notes.md'),
    ]);

    expect(prompt, contains('Review this'));
    expect(prompt, contains('- image "screenshot.png": /tmp/screenshot.png'));
    expect(prompt, contains('- file "notes.md": /tmp/notes.md'));
    expect(isImageAttachmentPath('/tmp/screenshot.png'), isTrue);
    expect(isImageAttachmentPath('/tmp/notes.md'), isFalse);
  });

  test('QueuedChatInput preview prefers display text', () {
    final queued = QueuedChatInput(
      id: 1,
      input: 'Attached files:\n- file "notes.md": /tmp/notes.md',
      displayText: 'Review attached notes',
      attachments: [ChatAttachment.fromPath('/tmp/notes.md')],
    );

    expect(queued.preview, 'Review attached notes');
    expect(queued.attachments, hasLength(1));
  });

  test('terminal helpers format prompt and strip ANSI codes', () {
    expect(terminalPrompt('/Users/dev/workspace/taste-code'), 'taste-code');
    expect(stripAnsiCodes('\u001b[31merror\u001b[0m'), 'error');
  });
}
