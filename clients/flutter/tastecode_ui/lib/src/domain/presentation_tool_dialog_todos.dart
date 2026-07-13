// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

void showToolFullDetailDialog(BuildContext context, RuntimeTool tool) {
  final data = toolFullData(tool);
  showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text(
        buildToolLineSummary(tool).title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
            color: context.tcPalette.text, fontSize: tcToolCallFontSize),
      ),
      content: SizedBox(
        width: 720,
        height: 520,
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xff11151f),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: context.tcPalette.line),
          ),
          child: SingleChildScrollView(
            child: SelectableText(
              data,
              style: const TextStyle(
                color: tcTerminalText,
                fontSize: tcToolCallFontSize,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text(
            'Close',
            style: TextStyle(fontSize: tcToolCallFontSize),
          ),
        ),
      ],
    ),
  );
}

List<TodoListItem> extractTodoListItems(Iterable<RuntimeTool> tools) {
  final fallbackTodos = <TodoListItem>[];
  for (final tool in tools) {
    final name = tool.name.toLowerCase();
    if (!name.contains('todo') && !name.contains('plan')) {
      continue;
    }
    final toolTodos = <TodoListItem>[
      ..._extractTodosFromText(tool.output),
      ..._extractTodosFromText(tool.input),
    ];
    if (_isTodoWriteToolName(name) && toolTodos.isNotEmpty) {
      return _dedupeTodoList(toolTodos);
    }
    fallbackTodos.addAll(toolTodos);
  }
  return _dedupeTodoList(fallbackTodos);
}

bool _isTodoWriteToolName(String name) {
  final normalized = name.replaceAll('_', '').replaceAll('-', '');
  return normalized == 'todowrite' || normalized == 'todo';
}

List<TodoListItem> _dedupeTodoList(List<TodoListItem> todos) {
  final seen = <String>{};
  return [
    for (final todo in todos)
      if (todo.content.trim().isNotEmpty && seen.add(todo.content)) todo,
  ];
}

List<TodoListItem> _extractTodosFromText(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  try {
    return _extractTodosFromDecoded(jsonDecode(trimmed));
  } catch (_) {
    return _extractTodosFromLines(trimmed);
  }
}

List<TodoListItem> _extractTodosFromDecoded(Object? decoded) {
  final todos = <TodoListItem>[];
  if (decoded is Map) {
    final list = decoded['newTodos'] ??
        decoded['new_todos'] ??
        decoded['todos'] ??
        decoded['todo'] ??
        decoded['plan'];
    if (list is List) {
      for (final item in list) {
        if (item is Map) {
          final content =
              item['content'] ?? item['step'] ?? item['title'] ?? item['text'];
          if (content != null) {
            todos.add(TodoListItem(
              content: content.toString(),
              activeForm:
                  (item['activeForm'] ?? item['active_form'] ?? '').toString(),
              status: todoStatusFromString(
                  (item['status'] ?? item['state'] ?? '').toString()),
            ));
          }
        } else if (item != null) {
          todos.add(TodoListItem(
            content: item.toString(),
            status: TodoStatus.pending,
          ));
        }
      }
    }
  } else if (decoded is List) {
    for (final item in decoded) {
      todos.addAll(_extractTodosFromDecoded(item));
    }
  }
  return todos;
}

List<TodoListItem> _extractTodosFromLines(String raw) {
  final todos = <TodoListItem>[];
  for (final line in raw.split('\n')) {
    final trimmed = line.trim();
    if (!trimmed.startsWith('- [') && !trimmed.toLowerCase().contains('todo')) {
      continue;
    }
    var status = TodoStatus.pending;
    if (trimmed.startsWith('- [x]') || trimmed.startsWith('- [X]')) {
      status = TodoStatus.completed;
    } else if (trimmed.contains('[~]') ||
        trimmed.toLowerCase().contains('in_progress')) {
      status = TodoStatus.inProgress;
    }
    final content = trimmed
        .replaceFirst(RegExp(r'^[-*]\s*\[[ xX~]\]\s*'), '')
        .replaceFirst(RegExp(r'^todo[:\s-]*', caseSensitive: false), '')
        .trim();
    if (content.isNotEmpty) {
      todos.add(TodoListItem(content: content, status: status));
    }
  }
  return todos;
}
