// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

enum TodoStatus { pending, inProgress, completed }

class TodoListItem {
  const TodoListItem({
    required this.content,
    required this.status,
    this.activeForm = '',
  });

  factory TodoListItem.fromJson(Map<String, dynamic> json) {
    return TodoListItem(
      content: _string(json['content'],
          fallback: _string(json['task'],
              fallback: _string(json['title'],
                  fallback:
                      _string(json['text'], fallback: _string(json['step']))))),
      activeForm:
          _string(json['activeForm'], fallback: _string(json['active_form'])),
      status: _todoStatus(_string(json['status'],
          fallback: _string(json['state'], fallback: 'pending'))),
    );
  }

  final String content;
  final TodoStatus status;
  final String activeForm;
}

class TodoProgress {
  const TodoProgress({
    required this.total,
    required this.completed,
    required this.inProgress,
  });

  final int total;
  final int completed;
  final int inProgress;

  int get pending => (total - completed - inProgress).clamp(0, total);
  double get percent => total == 0 ? 0 : completed / total;
}

TodoProgress buildTodoProgress(List<TodoListItem> todos) {
  return TodoProgress(
    total: todos.length,
    completed:
        todos.where((todo) => todo.status == TodoStatus.completed).length,
    inProgress:
        todos.where((todo) => todo.status == TodoStatus.inProgress).length,
  );
}

List<TodoListItem> activeTodoPopupTodos(
  List<TodoListItem> todos, {
  required bool turnActive,
}) {
  if (!turnActive || todos.isEmpty) {
    return const [];
  }
  return todos;
}

List<TodoListItem> mergeTodoLists(
  List<TodoListItem> persisted,
  List<TodoListItem> transient,
) {
  if (persisted.isEmpty) {
    return transient;
  }
  if (transient.isEmpty) {
    return persisted;
  }
  final byContent = <String, TodoListItem>{};
  for (final todo in persisted) {
    final key = todo.content.trim();
    if (key.isNotEmpty) {
      byContent[key] = todo;
    }
  }
  for (final todo in transient) {
    final key = todo.content.trim();
    if (key.isNotEmpty) {
      byContent[key] = todo;
    }
  }
  return byContent.values.toList();
}

Color todoStatusColor(TodoStatus status) {
  return switch (status) {
    TodoStatus.completed => _green,
    TodoStatus.inProgress => _yellow,
    TodoStatus.pending => _muted,
  };
}

IconData todoStatusIcon(TodoStatus status) {
  return switch (status) {
    TodoStatus.completed => Icons.check_circle,
    TodoStatus.inProgress => Icons.radio_button_checked,
    TodoStatus.pending => Icons.radio_button_unchecked,
  };
}
