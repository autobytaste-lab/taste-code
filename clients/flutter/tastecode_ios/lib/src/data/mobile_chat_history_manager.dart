part of '../../main.dart';

class MobileChatArchiveResult {
  const MobileChatArchiveResult({
    required this.accepted,
    required this.archivedActiveChat,
    this.reason = '',
  });

  final bool accepted;
  final bool archivedActiveChat;
  final String reason;
}

class MobileChatHistoryManager {
  final _historyByWorkspace = <String, List<ProjectChatHistoryItem>>{};
  final _archivedIdsByWorkspace = <String, Set<String>>{};
  final _activeChatIdByWorkspace = <String, String>{};
  final _pendingArchiveIdsByWorkspace = <String, Set<String>>{};

  void clear() {
    _historyByWorkspace.clear();
    _archivedIdsByWorkspace.clear();
    _activeChatIdByWorkspace.clear();
    _pendingArchiveIdsByWorkspace.clear();
  }

  Map<String, List<ProjectChatHistoryItem>> get historyByWorkspace =>
      _historyByWorkspace;

  Map<String, String> get activeChatIdByWorkspace => _activeChatIdByWorkspace;

  Set<String> archivedIdsForWorkspace(String workspacePath) {
    return Set.unmodifiable(
      _archivedIdsByWorkspace[normalizeWorkspacePath(workspacePath)] ??
          const <String>{},
    );
  }

  List<ProjectChatHistoryItem> historyForWorkspace(String workspacePath) {
    return List.unmodifiable(
      _historyByWorkspace[normalizeWorkspacePath(workspacePath)] ??
          const <ProjectChatHistoryItem>[],
    );
  }

  String activeChatIdForWorkspace(String workspacePath) {
    return _activeChatIdByWorkspace[normalizeWorkspacePath(workspacePath)] ??
        '';
  }

  void setActiveChatId(String workspacePath, String chatId) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final id = normalizeChatHistoryId(chatId);
    if (workspace.isEmpty || id.isEmpty) {
      return;
    }
    _activeChatIdByWorkspace[workspace] = id;
  }

  void clearActiveChatId(String workspacePath) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isNotEmpty) {
      _activeChatIdByWorkspace.remove(workspace);
    }
  }

  void replaceHistory(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    _historyByWorkspace[workspace] = visibleHistory(workspace, history);
  }

  List<ProjectChatHistoryItem> visibleHistory(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    return filterArchivedChatHistory(
      history,
      _hiddenIdsForWorkspace(workspace),
    );
  }

  void markArchived(String workspacePath, Iterable<String> ids) {
    _addIds(_archivedIdsByWorkspace, workspacePath, ids);
  }

  MobileChatArchiveResult beginArchive({
    required String workspacePath,
    required ProjectChatHistoryItem item,
    required String activeWorkspacePath,
    required bool standaloneChatActive,
  }) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final chatId = normalizeChatHistoryId(item.chatId);
    if (workspace.isEmpty || chatId.isEmpty) {
      return const MobileChatArchiveResult(
        accepted: false,
        archivedActiveChat: false,
        reason: 'missing chat',
      );
    }
    if (item.running) {
      return const MobileChatArchiveResult(
        accepted: false,
        archivedActiveChat: false,
        reason: 'chat running',
      );
    }
    if (_isHidden(workspace, chatId)) {
      return const MobileChatArchiveResult(
        accepted: false,
        archivedActiveChat: false,
        reason: 'already archived',
      );
    }

    _addIds(_pendingArchiveIdsByWorkspace, workspace, [chatId]);
    _removeFromVisibleHistory(workspace, chatId);
    final archivedActiveChat =
        !standaloneChatActive &&
        sameWorkspacePath(activeWorkspacePath, workspace) &&
        _activeChatIdByWorkspace[workspace] == chatId;
    return MobileChatArchiveResult(
      accepted: true,
      archivedActiveChat: archivedActiveChat,
    );
  }

  void commitArchive(String workspacePath, String chatId) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final id = normalizeChatHistoryId(chatId);
    if (workspace.isEmpty || id.isEmpty) {
      return;
    }
    _removeIds(_pendingArchiveIdsByWorkspace, workspace, [id]);
    markArchived(workspace, [id]);
    _removeFromVisibleHistory(workspace, id);
  }

  void rollbackArchive(String workspacePath, String chatId) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final id = normalizeChatHistoryId(chatId);
    if (workspace.isEmpty || id.isEmpty) {
      return;
    }
    _removeIds(_pendingArchiveIdsByWorkspace, workspace, [id]);
  }

  Set<String> _hiddenIdsForWorkspace(String workspacePath) {
    final workspace = normalizeWorkspacePath(workspacePath);
    return <String>{
      ...?_archivedIdsByWorkspace[workspace],
      ...?_pendingArchiveIdsByWorkspace[workspace],
    };
  }

  bool _isHidden(String workspacePath, String chatId) {
    return _hiddenIdsForWorkspace(
      workspacePath,
    ).contains(normalizeChatHistoryId(chatId));
  }

  void _removeFromVisibleHistory(String workspacePath, String chatId) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final id = normalizeChatHistoryId(chatId);
    final current = _historyByWorkspace[workspace];
    if (current == null) {
      return;
    }
    _historyByWorkspace[workspace] = current
        .where((item) => normalizeChatHistoryId(item.chatId) != id)
        .toList(growable: false);
  }

  void _addIds(
    Map<String, Set<String>> target,
    String workspacePath,
    Iterable<String> ids,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final bucket = target.putIfAbsent(workspace, () => <String>{});
    for (final id in ids.map(normalizeChatHistoryId)) {
      if (id.isNotEmpty) {
        bucket.add(id);
      }
    }
  }

  void _removeIds(
    Map<String, Set<String>> target,
    String workspacePath,
    Iterable<String> ids,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final bucket = target[workspace];
    if (bucket == null) {
      return;
    }
    for (final id in ids.map(normalizeChatHistoryId)) {
      bucket.remove(id);
    }
    if (bucket.isEmpty) {
      target.remove(workspace);
    }
  }
}
