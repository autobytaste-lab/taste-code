import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;

import 'package:desktop_drop/desktop_drop.dart';
import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:xterm/xterm.dart';

const _defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://127.0.0.1:8765',
);

const _blue = Color(0xff7dd3fc);
const _appBackground = Color(0xff151923);
const _surface = Color(0xff202635);
const _sidebarBackground = Color(0xff171c28);
const _line = Color(0xff3b4352);
const _text = Color(0xfff2f4f8);
const _muted = Color(0xffa8b0c0);
const _softGrey = Color(0xff242b3a);
const _softBlue = Color(0x187dd3fc);
const _green = Color(0xff83d982);
const _red = Color(0xffff6b8a);
const _yellow = Color(0xfff0d35a);
const _terminalBackground = Color(0xff0b0e14);
const _terminalText = Color(0xffd9e2f2);
const _minLeftSidebarWidth = 220.0;
const _defaultLeftSidebarWidth = 292.0;
const _maxLeftSidebarWidth = 520.0;
const _minRightPanelWidth = 360.0;
const _defaultRightPanelWidth = 560.0;
const _maxRightPanelWidth = 820.0;
const _permissionModeReadOnly = 'read-only';
const _permissionModeWorkspaceWrite = 'workspace-write';
const _permissionModeDangerFullAccess = 'danger-full-access';

const _tasteCodeTerminalTheme = TerminalTheme(
  cursor: Color(0xfff0d35a),
  selection: Color(0x667dd3fc),
  foreground: _terminalText,
  background: _terminalBackground,
  black: Color(0xff000000),
  red: Color(0xffff6b8a),
  green: Color(0xff83d982),
  yellow: Color(0xfff0d35a),
  blue: Color(0xff7dd3fc),
  magenta: Color(0xffc084fc),
  cyan: Color(0xff67e8f9),
  white: Color(0xfff2f4f8),
  brightBlack: Color(0xff6f7787),
  brightRed: Color(0xffff8fa3),
  brightGreen: Color(0xffa7f3a5),
  brightYellow: Color(0xffffe68a),
  brightBlue: Color(0xffbae6fd),
  brightMagenta: Color(0xffd8b4fe),
  brightCyan: Color(0xffa5f3fc),
  brightWhite: Color(0xffffffff),
  searchHitBackground: Color(0x99f0d35a),
  searchHitBackgroundCurrent: Color(0xcc83d982),
  searchHitForeground: Color(0xff0b0e14),
);

void main() {
  runApp(TasteCodeApp(api: TasteCodeApi(baseUrl: _defaultApiBaseUrl)));
}

class TasteCodeApp extends StatelessWidget {
  const TasteCodeApp({super.key, required this.api});

  final TasteCodeApi api;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        colorScheme: ColorScheme.fromSeed(
          seedColor: _yellow,
          brightness: Brightness.dark,
          primary: _yellow,
          surface: _surface,
        ),
        scaffoldBackgroundColor: _appBackground,
        dividerColor: _line,
        fontFamily: 'monospace',
        textTheme: ThemeData.dark().textTheme.apply(
              bodyColor: _text,
              displayColor: _text,
            ),
      ),
      home: TasteCodeHome(api: api),
    );
  }
}

class TasteCodeHome extends StatefulWidget {
  const TasteCodeHome({super.key, required this.api});

  final TasteCodeApi api;

  @override
  State<TasteCodeHome> createState() => _TasteCodeHomeState();
}

class _TasteCodeHomeState extends State<TasteCodeHome> {
  final _inputController = TextEditingController();
  final _sidebarSearchController = TextEditingController();
  final _scrollController = ScrollController();
  final _focusNode = FocusNode();
  final _sidebarSearchFocusNode = FocusNode();
  final _chats = <ChatConversation>[];

  RuntimeSession? _session;
  RuntimeSettings? _settings;
  FileEntry? _projectRoot;
  RuntimeDiff? _diff;
  List<ProjectChatHistoryItem> _chatHistory = const [];
  List<TodoListItem> _workspaceTodos = const [];
  List<SidebarProject> _extraProjects = const [];
  List<ChatAttachment> _pendingAttachments = const [];
  final _embeddedTerminals = <EmbeddedTerminalSession>[];
  List<RuntimeLogEntry> _developerLogs = const [];
  List<RuntimeLogSource> _developerLogSources = const [];
  String _activeChatId = '';
  String? _activeEmbeddedTerminalId;
  int _nextChatId = 1;
  int _nextQueuedInputId = 1;
  int _nextEmbeddedTerminalId = 1;
  bool _leftSidebarVisible = true;
  bool _rightPanelVisible = true;
  bool _terminalVisible = false;
  bool _developerLogsVisible = false;
  bool _developerLogsLoading = false;
  bool _projectHistoryExpanded = true;
  bool _attachmentDropActive = false;
  double _leftSidebarWidth = _defaultLeftSidebarWidth;
  double _rightPanelWidth = _defaultRightPanelWidth;
  String _sidebarSearch = '';
  String _developerLogsError = '';
  Timer? _developerLogsTimer;
  Timer? _turnElapsedTimer;
  ReviewPanelMode _reviewMode = ReviewPanelMode.todos;

  @override
  void initState() {
    super.initState();
    _createLocalChat(activate: true);
    _loadSession();
  }

  ChatConversation get _activeChat {
    if (_chats.isEmpty) {
      return _createLocalChat(activate: true);
    }
    for (final chat in _chats) {
      if (chat.id == _activeChatId) {
        return chat;
      }
    }
    _activeChatId = _chats.first.id;
    return _chats.first;
  }

  List<ChatMessage> get _messages => _activeChat.messages;
  List<RuntimeTool> get _toolFeed => _activeChat.toolFeed;
  List<QueuedChatInput> get _queuedInputs => _activeChat.queuedInputs;
  set _queuedInputs(List<QueuedChatInput> value) {
    _activeChat.queuedInputs = value;
  }

  ChatMessage? get _activeAssistant => _activeChat.activeAssistant;

  bool get _busy => _activeChat.busy;

  String get _status => _activeChat.status;
  set _status(String value) {
    _activeChat.status = value;
  }

  RuntimeContext? get _context => _activeChat.context;
  set _context(RuntimeContext? value) {
    _activeChat.context = value;
  }

  ChatConversation _createLocalChat({required bool activate}) {
    final chat = ChatConversation(
      id: 'local-${_nextChatId++}',
      title: 'New chat',
      context: _session == null
          ? null
          : RuntimeContext(
              used: _session!.contextUsed,
              max: _session!.contextMax,
            ),
    );
    _chats.insert(0, chat);
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
    }
    return chat;
  }

  void _syncTurnElapsedTimer() {
    final hasRunningTurn = _chats.any((chat) => chat.busy);
    if (!hasRunningTurn) {
      _turnElapsedTimer?.cancel();
      _turnElapsedTimer = null;
      return;
    }
    if (_turnElapsedTimer != null) {
      return;
    }
    _turnElapsedTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted) {
        return;
      }
      if (!_chats.any((chat) => chat.busy)) {
        _turnElapsedTimer?.cancel();
        _turnElapsedTimer = null;
        return;
      }
      setState(() {});
    });
  }

  @override
  void dispose() {
    _inputController.dispose();
    _sidebarSearchController.dispose();
    _scrollController.dispose();
    _focusNode.dispose();
    _sidebarSearchFocusNode.dispose();
    _developerLogsTimer?.cancel();
    _turnElapsedTimer?.cancel();
    for (final terminal in _embeddedTerminals) {
      terminal.dispose();
    }
    for (final chat in _chats) {
      unawaited(chat.activeTurnSubscription?.cancel());
    }
    widget.api.dispose();
    super.dispose();
  }

  Future<void> _loadSession() async {
    setState(() {
      _status = 'connecting';
    });
    try {
      final session = await widget.api.fetchSession();
      if (!mounted) {
        return;
      }
      setState(() {
        _session = session;
        _context =
            RuntimeContext(used: session.contextUsed, max: session.contextMax);
        _status = 'ready';
      });
      unawaited(_loadWorkspacePanels());
      unawaited(_loadSettings());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'runtime offline';
        _messages
            .add(ChatMessage.assistant('Runtime connection failed: $error'));
      });
    }
  }

  Future<void> _loadSettings() async {
    try {
      final settings = await widget.api.fetchSettings();
      if (!mounted) {
        return;
      }
      setState(() {
        _settings = settings;
      });
    } catch (_) {
      // Settings are optional for older runtime servers.
    }
  }

  Future<void> _saveWebUISettings(WebUISettings webUI) async {
    setState(() {
      _status = 'saving settings';
    });
    try {
      final settings = await widget.api.updateSettings(RuntimeSettings(
        webUI: webUI,
        permissionMode: _activePermissionMode,
      ));
      if (!mounted) {
        return;
      }
      setState(() {
        _settings = settings;
        _status = 'settings saved';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'settings failed';
        _messages.add(ChatMessage.assistant('Settings save failed: $error'));
      });
    }
  }

  String get _activePermissionMode {
    final settingsMode = _settings?.permissionMode.trim() ?? '';
    if (settingsMode.isNotEmpty) {
      return normalizePermissionMode(settingsMode);
    }
    final sessionMode = _session?.permissionMode.trim() ?? '';
    if (sessionMode.isNotEmpty) {
      return normalizePermissionMode(sessionMode);
    }
    return _permissionModeDangerFullAccess;
  }

  Future<void> _setPermissionMode(String mode) async {
    final next = normalizePermissionMode(mode);
    final current = _activePermissionMode;
    if (next == current) {
      setState(() {
        _status = 'permission unchanged';
      });
      return;
    }
    if (next == _permissionModeDangerFullAccess) {
      final allowed = await _requestMacOSFullDiskAccess();
      if (!allowed) {
        return;
      }
    }
    setState(() {
      _status = 'updating permission';
    });
    try {
      final settings = await widget.api.updatePermissionMode(next);
      if (!mounted) {
        return;
      }
      setState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        _status = 'permission updated';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'permission failed';
        _messages.add(
          ChatMessage.assistant('Permission mode update failed: $error'),
        );
      });
    }
  }

  Future<bool> _requestMacOSFullDiskAccess() async {
    if (!io.Platform.isMacOS) {
      return true;
    }
    final proceed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: _surface,
        title: const Text('Allow full disk access',
            style: TextStyle(color: _text)),
        content: const Text(
          'macOS requires Full Disk Access to be enabled in System Settings. '
          'Enable TasteCode, tastecode_ui, or the terminal app that started the runtime in Privacy & Security, then return here.',
          style: TextStyle(color: _muted),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Open System Settings'),
          ),
        ],
      ),
    );
    if (proceed != true) {
      return false;
    }
    try {
      final result = await io.Process.run('/usr/bin/open', const [
        'x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles',
      ]);
      if (result.exitCode != 0 && mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Unable to open System Settings: $result')),
        );
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Unable to open System Settings: $error')),
        );
      }
    }
    return true;
  }

  Future<void> _loadWorkspacePanels() async {
    try {
      final files = await widget.api.fetchFiles();
      final chatHistory = await widget.api.fetchProjectChatHistory();
      var todos = _workspaceTodos;
      try {
        todos = await widget.api.fetchTodos();
      } catch (_) {
        // Older web UI bridges may not expose persisted todos yet.
      }
      final diff = await widget.api.fetchDiff();
      if (!mounted) {
        return;
      }
      setState(() {
        _projectRoot = files;
        _chatHistory = chatHistory;
        _workspaceTodos = todos;
        _diff = diff;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'workspace panel error';
      });
    }
  }

  Future<void> _refreshDiff() async {
    try {
      final diff = await widget.api.fetchDiff();
      if (!mounted) {
        return;
      }
      setState(() {
        _diff = diff;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'diff refresh failed';
      });
    }
  }

  Future<void> _refreshTodos() async {
    try {
      final todos = await widget.api.fetchTodos();
      if (!mounted) {
        return;
      }
      setState(() {
        _workspaceTodos = todos;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'todo refresh failed';
      });
    }
  }

  Future<void> _createTerminal() async {
    final name = 'Terminal ${_nextEmbeddedTerminalId++}';
    EmbeddedTerminalSession? terminal;
    setState(() {
      _terminalVisible = true;
      _status = 'terminal connecting';
    });
    try {
      final runtimeTerminal = await widget.api.createTerminal(
        name: name,
        cwd: _terminalWorkspaceCWD,
      );
      terminal = EmbeddedTerminalSession(
        id: runtimeTerminal.id,
        name: runtimeTerminal.name,
        cwd: runtimeTerminal.cwd,
      );
      if (!mounted) {
        terminal.dispose();
        return;
      }
      final session = terminal;
      setState(() {
        _embeddedTerminals.add(session);
        _activeEmbeddedTerminalId = session.id;
      });
      await terminal.connect(widget.api, onExit: (code) {
        if (!mounted) {
          return;
        }
        setState(() {
          _status =
              code >= 0 ? 'terminal exited $code' : 'terminal disconnected';
        });
      });
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'terminal ready';
      });
    } catch (error) {
      terminal?.dispose();
      if (!mounted) {
        return;
      }
      setState(() {
        if (terminal != null) {
          _embeddedTerminals.removeWhere((item) => item.id == terminal!.id);
        }
        _status = 'terminal create failed';
      });
    }
  }

  void _clearActiveTerminalHistory() {
    final terminal = _activeEmbeddedTerminal;
    if (terminal == null) {
      return;
    }
    setState(() {
      terminal.clear();
      _status = 'terminal cleared';
    });
  }

  void _setDeveloperLogsVisible(bool visible) {
    setState(() {
      _developerLogsVisible = visible;
      if (visible) {
        _terminalVisible = false;
      }
    });
    if (visible) {
      _startDeveloperLogPolling();
      unawaited(_refreshDeveloperLogs());
    } else {
      _developerLogsTimer?.cancel();
      _developerLogsTimer = null;
    }
  }

  void _startDeveloperLogPolling() {
    _developerLogsTimer?.cancel();
    _developerLogsTimer = Timer.periodic(const Duration(seconds: 2), (_) {
      if (!mounted || !_developerLogsVisible) {
        return;
      }
      unawaited(_refreshDeveloperLogs(quiet: true));
    });
  }

  Future<void> _refreshDeveloperLogs({bool quiet = false}) async {
    if (!quiet && mounted) {
      setState(() {
        _developerLogsLoading = true;
        _developerLogsError = '';
      });
    }
    try {
      final snapshot = await widget.api.fetchLogs(limit: 2000);
      if (!mounted) {
        return;
      }
      setState(() {
        _developerLogSources = snapshot.sources;
        _developerLogs = snapshot.lines;
        _developerLogsError = snapshot.error;
        _developerLogsLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _developerLogsError = error.toString();
        _developerLogsLoading = false;
      });
    }
  }

  EmbeddedTerminalSession? get _activeEmbeddedTerminal {
    final id = _activeEmbeddedTerminalId;
    if (id == null) {
      return _embeddedTerminals.isEmpty ? null : _embeddedTerminals.first;
    }
    for (final terminal in _embeddedTerminals) {
      if (terminal.id == id) {
        return terminal;
      }
    }
    return _embeddedTerminals.isEmpty ? null : _embeddedTerminals.first;
  }

  String get _terminalWorkspaceCWD {
    final sessionCWD = _session?.cwd.trim();
    if (sessionCWD != null && sessionCWD.isNotEmpty) {
      return sessionCWD;
    }
    final rootPath = _projectRoot?.path.trim();
    if (rootPath != null && rootPath.isNotEmpty) {
      return rootPath;
    }
    return io.Directory.current.path;
  }

  void _startNewLocalChat() {
    setState(() {
      _createLocalChat(activate: true);
    });
    _focusNode.requestFocus();
  }

  void _insertPrompt(String prompt) {
    _inputController.text = prompt;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    _focusNode.requestFocus();
  }

  void _openProjectHistory(ProjectChatHistoryItem item) {
    if (item.chatId.trim().isNotEmpty) {
      setState(() {
        _activeChatId = item.chatId;
      });
      _focusNode.requestFocus();
      return;
    }
    _insertPrompt(
      'Continue from project chat "${item.title}" and use the current project context.',
    );
  }

  String get _activeChatTitle {
    return _activeChat.resolvedTitle;
  }

  List<ProjectChatHistoryItem> get _projectChatHistory {
    final local = _chats
        .map((chat) => ProjectChatHistoryItem.fromChat(
              chat,
              active: chat.id == _activeChatId,
            ))
        .toList();
    return [
      ...local,
      for (final item in _chatHistory) item,
    ];
  }

  String get _projectName {
    final name = _projectRoot?.name.trim();
    if (name != null && name.isNotEmpty) {
      return name;
    }
    final cwd = _session?.cwd.trim();
    if (cwd != null && cwd.isNotEmpty) {
      return cwd.split(RegExp(r'[/\\]+')).last;
    }
    return 'taste-code';
  }

  List<SidebarProject> get _sidebarProjects {
    final currentPath = _session?.cwd.trim() ?? '';
    final current = SidebarProject(
      name: _projectName,
      path: currentPath,
      active: true,
      runtime: true,
    );
    return [
      current,
      for (final project in _extraProjects)
        if (project.path.trim().isNotEmpty && project.path != currentPath)
          project,
    ];
  }

  List<TodoListItem> get _visibleTodos {
    return mergeTodoLists(_workspaceTodos, _currentTurnTodos);
  }

  List<TodoListItem> get _currentTurnTodos {
    final tools = _toolFeed.isNotEmpty
        ? _toolFeed
        : (_activeAssistant?.tools.values ??
            (_messages.isNotEmpty
                ? _messages.last.tools.values
                : <RuntimeTool>[]));
    return extractTodoListItems(tools);
  }

  List<TodoListItem> get _activeTodoPopupTodos {
    return activeTodoPopupTodos(
      _currentTurnTodos,
      turnActive: _busy && (_activeAssistant?.turnDone == false),
    );
  }

  void _toggleProjectHistory() {
    setState(() {
      _projectHistoryExpanded = !_projectHistoryExpanded;
    });
  }

  Future<void> _openAddProjectDialog() async {
    final project = await showDialog<SidebarProject>(
      context: context,
      builder: (context) => const _AddProjectDialog(),
    );
    if (project == null || project.path.trim().isEmpty || !mounted) {
      return;
    }
    setState(() {
      _extraProjects = [
        project,
        for (final item in _extraProjects)
          if (item.path != project.path) item,
      ];
      _status = 'project added';
    });
  }

  void _openSidebarProject(SidebarProject project) {
    if (project.active) {
      setState(() {
        _projectHistoryExpanded = true;
      });
      return;
    }
    _insertPrompt(
      'Use project at "${project.path}" as the target project. Inspect it before making changes.',
    );
  }

  Future<void> _revealSidebarProject(SidebarProject project) async {
    final path = project.path.trim();
    if (path.isEmpty) {
      setState(() {
        _status = 'project path missing';
      });
      return;
    }
    setState(() {
      _status = io.Platform.isMacOS ? 'opening finder' : 'opening folder';
    });
    try {
      if (!await io.Directory(path).exists()) {
        throw Exception('folder does not exist: $path');
      }
      final command = io.Platform.isMacOS
          ? '/usr/bin/open'
          : io.Platform.isWindows
              ? 'explorer'
              : 'xdg-open';
      final result = await io.Process.run(command, [path]);
      if (!mounted) {
        return;
      }
      if (result.exitCode != 0) {
        final stderr = result.stderr.toString().trim();
        throw Exception(
            stderr.isEmpty ? 'open exited ${result.exitCode}' : stderr);
      }
      setState(() {
        _status = io.Platform.isMacOS ? 'finder opened' : 'folder opened';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'open folder failed';
        _messages
            .add(ChatMessage.assistant('Open project folder failed: $error'));
      });
    }
  }

  void _openSettingsDialog() {
    showDialog<void>(
      context: context,
      builder: (context) => _SettingsDialog(
        settings: _settings,
        permissionMode: _activePermissionMode,
        onReload: _loadSettings,
        onSaveWebUI: _saveWebUISettings,
        onSavePermissionMode: _setPermissionMode,
      ),
    );
  }

  Future<void> _openPluginManagerDialog() async {
    setState(() {
      _status = 'loading plugins';
    });
    try {
      final plugins = await widget.api.fetchPlugins();
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'ready';
      });
      await showDialog<void>(
        context: context,
        builder: (context) => _PluginManagerDialog(
          initialPlugins: plugins,
          onRefresh: widget.api.fetchPlugins,
          onSetEnabled: widget.api.setPluginEnabled,
        ),
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'plugin load failed';
        _messages.add(ChatMessage.assistant('Plugin manager failed: $error'));
      });
    }
  }

  Future<void> _pickAttachments() async {
    if (!mounted) {
      return;
    }
    setState(() {
      _status = 'selecting files';
    });
    try {
      final files = await openFiles();
      if (files.isEmpty) {
        if (!mounted) {
          return;
        }
        setState(() {
          _status = _pendingAttachments.isEmpty
              ? 'ready'
              : '${_pendingAttachments.length} attached';
        });
        return;
      }
      _addAttachmentFiles(files);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'file picker failed';
        _messages.add(ChatMessage.assistant('File picker failed: $error'));
      });
    }
  }

  void _addAttachmentFiles(Iterable<XFile> files) {
    _addAttachmentPaths(files.map((file) => file.path));
  }

  void _addAttachmentPaths(Iterable<String> paths) {
    final next = <ChatAttachment>[
      ..._pendingAttachments,
    ];
    final seen = next.map((item) => item.path).toSet();
    for (final rawPath in paths) {
      final path = rawPath.trim();
      if (path.isEmpty || !seen.add(path)) {
        continue;
      }
      next.add(ChatAttachment.fromPath(path));
    }
    if (!mounted) {
      return;
    }
    setState(() {
      _pendingAttachments = next;
      _attachmentDropActive = false;
      if (next.isNotEmpty) {
        _status = '${next.length} attached';
      }
    });
  }

  void _removeAttachment(ChatAttachment attachment) {
    setState(() {
      _pendingAttachments = [
        for (final item in _pendingAttachments)
          if (item.path != attachment.path) item,
      ];
      _status = _pendingAttachments.isEmpty
          ? 'ready'
          : '${_pendingAttachments.length} attached';
    });
  }

  void _removeQueuedInput(QueuedChatInput queued) {
    setState(() {
      _queuedInputs = [
        for (final item in _queuedInputs)
          if (item.id != queued.id) item,
      ];
      if (_queuedInputs.isEmpty && !_busy) {
        _status = 'ready';
      } else if (_queuedInputs.isNotEmpty) {
        _status = '${_queuedInputs.length} queued';
      }
    });
  }

  void _setAttachmentDropActive(bool active) {
    if (_attachmentDropActive == active) {
      return;
    }
    setState(() {
      _attachmentDropActive = active;
    });
  }

  Future<void> _stopActiveChatTurn() async {
    final chat = _activeChat;
    final subscription = chat.activeTurnSubscription;
    if (!chat.busy) {
      return;
    }
    setState(() {
      chat.stopRequested = true;
      chat.status = 'stopping';
    });
    if (subscription == null) {
      return;
    }
    try {
      await subscription.cancel();
    } catch (_) {
      // The stream may already be closing after a network abort.
    }
    final done = chat.activeTurnDone;
    if (done != null && !done.isCompleted) {
      done.complete();
    }
  }

  Future<void> _sendCurrentInput() async {
    final chat = _activeChat;
    final typedInput = _inputController.text.trim();
    final attachments = List<ChatAttachment>.from(_pendingAttachments);
    if (typedInput.isEmpty && attachments.isEmpty) {
      return;
    }
    final input = composePromptWithAttachments(typedInput, attachments);
    final queued = QueuedChatInput(
      id: _nextQueuedInputId++,
      input: input,
      displayText: typedInput.isEmpty ? input : typedInput,
      attachments: attachments,
    );
    _inputController.clear();
    setState(() {
      _pendingAttachments = const [];
      _attachmentDropActive = false;
      if (chat.busy) {
        chat.queuedInputs = [...chat.queuedInputs, queued];
        chat.status = '${chat.queuedInputs.length} queued';
      }
    });
    if (chat.busy) {
      _focusNode.requestFocus();
      return;
    }
    await _runQueuedInputForChat(chat, queued);
  }

  Future<void> _runQueuedInputForChat(
    ChatConversation chat,
    QueuedChatInput queued,
  ) async {
    if (chat.busy) {
      setState(() {
        chat.queuedInputs = [queued, ...chat.queuedInputs];
        chat.status = '${chat.queuedInputs.length} queued';
      });
      return;
    }
    final user = ChatMessage.user(queued.input);
    final assistant = ChatMessage.assistant('', turnDone: false);
    setState(() {
      chat.busy = true;
      chat.status = 'running';
      chat.stopRequested = false;
      chat.activeTurnSubscription = null;
      chat.activeTurnDone = null;
      chat.messages.add(user);
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;
      chat.toolFeed.clear();
    });
    _syncTurnElapsedTimer();
    _scrollToBottomIfActive(chat);

    final done = Completer<void>();
    StreamSubscription<RuntimeEvent>? subscription;
    try {
      subscription =
          widget.api.streamTurn(queued.input, chatId: chat.id).listen(
        (event) {
          if (!mounted) {
            return;
          }
          _applyEventToChat(chat, event);
        },
        onError: (Object error, StackTrace stackTrace) {
          if (!done.isCompleted) {
            done.completeError(error, stackTrace);
          }
        },
        onDone: () {
          if (!done.isCompleted) {
            done.complete();
          }
        },
        cancelOnError: true,
      );
      setState(() {
        chat.activeTurnSubscription = subscription;
        chat.activeTurnDone = done;
      });
      if (chat.stopRequested) {
        await subscription.cancel();
        if (!done.isCompleted) {
          done.complete();
        }
      }
      await done.future;
    } catch (error) {
      if (!mounted) {
        return;
      }
      if (chat.stopRequested) {
        return;
      }
      setState(() {
        final assistant = _ensureAssistantForChat(chat);
        assistant.appendText('\nError: $error');
        assistant.markTurnDone();
        chat.status = 'error';
      });
      _scrollToBottomIfActive(chat);
    } finally {
      if (mounted) {
        QueuedChatInput? nextQueued;
        setState(() {
          final stopped = chat.stopRequested;
          chat.activeTurnSubscription = null;
          chat.activeTurnDone = null;
          chat.stopRequested = false;
          chat.busy = false;
          if (stopped) {
            final assistant = chat.activeAssistant;
            if (assistant != null) {
              if (assistant.text.trim().isEmpty) {
                assistant.setText('Stopped.');
              } else {
                assistant.appendText('\nStopped.\n');
              }
              assistant.markTurnDone();
            }
            chat.status = 'stopped';
          } else if (chat.status != 'error') {
            chat.activeAssistant?.markTurnDone();
          }
          if (chat.queuedInputs.isNotEmpty) {
            nextQueued = chat.queuedInputs.first;
            chat.queuedInputs = chat.queuedInputs.skip(1).toList();
            chat.status = chat.queuedInputs.isEmpty
                ? 'running queued'
                : '${chat.queuedInputs.length} queued';
          } else if (chat.status != 'error') {
            chat.status = 'ready';
          }
        });
        _syncTurnElapsedTimer();
        unawaited(_refreshTodos());
        if (nextQueued != null) {
          unawaited(_runQueuedInputForChat(chat, nextQueued!));
        } else {
          _focusNode.requestFocus();
        }
      }
    }
  }

  void _applyEventToChat(ChatConversation chat, RuntimeEvent event) {
    setState(() {
      switch (event.type) {
        case 'queued':
          chat.status = 'queued behind active turn';
          break;
        case 'start':
          chat.status = 'running';
          break;
        case 'text':
          _ensureAssistantForChat(chat).appendText(event.text);
          break;
        case 'tool':
          final tool = event.tool;
          if (tool != null) {
            _ensureAssistantForChat(chat).upsertTool(tool);
            _upsertToolFeedForChat(chat, tool);
          }
          break;
        case 'ask':
          final ask = event.ask;
          if (ask != null) {
            chat.status = 'waiting';
            _ensureAssistantForChat(chat).appendAsk(ask);
          }
          break;
        case 'context':
          if (event.context != null) {
            chat.context = event.context;
          }
          break;
        case 'provider':
          final provider = event.provider;
          final session = _session;
          if (provider != null && session != null) {
            _session = session.copyWith(
              model: provider.model.isEmpty ? null : provider.model,
              provider: provider.provider.isEmpty ? null : provider.provider,
              contextMax: provider.contextMax == 0 ? null : provider.contextMax,
            );
            if (provider.contextMax > 0 && chat.context != null) {
              chat.context = RuntimeContext(
                  used: chat.context!.used, max: provider.contextMax);
            }
          }
          break;
        case 'token_speed':
          final speed = event.tokenSpeed;
          if (speed != null) {
            chat.status =
                'prompt ${speed.promptProcessingMs}ms / ttft ${speed.timeToFirstTokenMs}ms / decode ${speed.decodeMs}ms';
          }
          break;
        case 'compaction':
          final compaction = event.compaction;
          if (compaction != null) {
            _ensureAssistantForChat(chat).appendText(
              '\n[context compacted: ${compaction.afterTokens} tokens]\n',
            );
          }
          break;
        case 'workforce':
          final workforce = event.workforce;
          if (workforce != null) {
            final count = workforce.teams.length + workforce.agents.length;
            if (count > 0) {
              chat.status = 'workforce $count active';
            }
          }
          break;
        case 'error':
          final assistant = _ensureAssistantForChat(chat);
          if (event.result?.output.trim().isNotEmpty ?? false) {
            assistant.insertTextBeforeToolsWhenEmpty(event.result!.output);
          }
          assistant.appendText('\nError: ${event.error}');
          assistant.markTurnDone();
          if (event.result?.context != null) {
            chat.context = event.result!.context;
          }
          chat.status = 'error';
          break;
        case 'done':
          final assistant = _ensureAssistantForChat(chat);
          final result = event.result;
          if (result != null) {
            if (assistant.text.trim().isEmpty &&
                result.output.trim().isNotEmpty) {
              assistant.insertTextBeforeToolsWhenEmpty(result.output);
            }
            for (final tool in result.tools) {
              assistant.upsertTool(tool);
              _upsertToolFeedForChat(chat, tool);
            }
            chat.context = result.context;
            final provider = result.provider;
            final session = _session;
            if (provider != null && session != null) {
              _session = session.copyWith(
                model: provider.model.isEmpty ? null : provider.model,
                provider: provider.provider.isEmpty ? null : provider.provider,
                contextMax:
                    provider.contextMax == 0 ? null : provider.contextMax,
              );
            }
          }
          assistant.markTurnDone();
          chat.status = 'ready';
          break;
      }
    });
    _scrollToBottomIfActive(chat);
  }

  Future<void> _answerAsk(RuntimeAsk ask, String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || ask.answered) {
      return;
    }
    setState(() {
      _status = 'answering';
    });
    try {
      await widget.api.answerAsk(ask.id, trimmed);
      if (!mounted) {
        return;
      }
      setState(() {
        ask.answer = trimmed;
        ask.answered = true;
        _status = _busy ? 'running' : 'ready';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        ask.error = error.toString();
        _status = 'answer failed';
      });
    }
  }

  ChatMessage _ensureAssistantForChat(ChatConversation chat) {
    if (chat.activeAssistant != null) {
      return chat.activeAssistant!;
    }
    final assistant = ChatMessage.assistant('', turnDone: !chat.busy);
    chat.activeAssistant = assistant;
    chat.messages.add(assistant);
    return assistant;
  }

  void _upsertToolFeedForChat(ChatConversation chat, RuntimeTool tool) {
    final index = chat.toolFeed.indexWhere((item) => item.key == tool.key);
    if (index >= 0) {
      chat.toolFeed[index] = mergeRuntimeTool(chat.toolFeed[index], tool);
      return;
    }
    chat.toolFeed.insert(0, tool);
    if (chat.toolFeed.length > 30) {
      chat.toolFeed.removeLast();
    }
  }

  void _scrollToBottomIfActive(ChatConversation chat) {
    if (chat.id == _activeChatId) {
      _scrollToBottom();
    }
  }

  void _scrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_scrollController.hasClients) {
        return;
      }
      _scrollController.animateTo(
        _scrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOut,
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: Column(
          children: [
            _Header(
              session: _session,
              title: _activeChatTitle,
              projectName: _projectName,
              diff: _diff,
              status: _status,
              apiBaseUrl: widget.api.baseUrl,
              leftSidebarVisible: _leftSidebarVisible,
              rightPanelVisible: _rightPanelVisible,
              terminalVisible: _terminalVisible,
              developerLogsVisible: _developerLogsVisible,
              onToggleLeftSidebar: () {
                setState(() {
                  _leftSidebarVisible = !_leftSidebarVisible;
                });
              },
              onToggleReviewPanel: () {
                setState(() {
                  _rightPanelVisible = !_rightPanelVisible;
                });
              },
              onNewChat: _startNewLocalChat,
              onRefreshWorkspace: _loadWorkspacePanels,
              onPrepareCommit: () => _insertPrompt(
                'Review the current workspace changes and prepare a concise commit summary.',
              ),
              onToggleTerminal: () {
                setState(() {
                  _terminalVisible = !_terminalVisible;
                  if (_terminalVisible) {
                    _developerLogsVisible = false;
                    _developerLogsTimer?.cancel();
                    _developerLogsTimer = null;
                  }
                  if (_terminalVisible && _embeddedTerminals.isEmpty) {
                    unawaited(_createTerminal());
                  }
                });
              },
              onToggleDeveloperLogs: () {
                _setDeveloperLogsVisible(!_developerLogsVisible);
              },
            ),
            Expanded(
              child: LayoutBuilder(
                builder: (context, constraints) {
                  final showLeft =
                      constraints.maxWidth >= 760 && _leftSidebarVisible;
                  final showRight =
                      constraints.maxWidth >= 1180 && _rightPanelVisible;
                  final maxSidebarWidth = _sidebarMaxWidth(
                    constraints.maxWidth,
                    showRight: showRight,
                  );
                  final sidebarWidth = _leftSidebarWidth
                      .clamp(_minLeftSidebarWidth, maxSidebarWidth)
                      .toDouble();
                  final maxRightPanelWidth = _rightPanelMaxWidth(
                    constraints.maxWidth,
                    showLeft: showLeft,
                    leftSidebarWidth: sidebarWidth,
                  );
                  final rightPanelWidth = _rightPanelWidth
                      .clamp(_minRightPanelWidth, maxRightPanelWidth)
                      .toDouble();
                  final terminalHeight =
                      constraints.maxHeight.clamp(280.0, 420.0).toDouble();
                  return Stack(
                    children: [
                      Positioned.fill(
                        child: Row(
                          children: [
                            if (showLeft)
                              SizedBox(
                                width: sidebarWidth,
                                child: _ProjectSidebar(
                                  projects: _sidebarProjects,
                                  history: _projectChatHistory,
                                  projectHistoryExpanded:
                                      _projectHistoryExpanded,
                                  searchController: _sidebarSearchController,
                                  searchFocusNode: _sidebarSearchFocusNode,
                                  searchQuery: _sidebarSearch,
                                  onSearchChanged: (value) {
                                    setState(() {
                                      _sidebarSearch = value;
                                    });
                                  },
                                  onNewChat: _startNewLocalChat,
                                  onAddProject: _openAddProjectDialog,
                                  onOpenProject: _openSidebarProject,
                                  onRevealProject: _revealSidebarProject,
                                  onToggleProjectHistory: _toggleProjectHistory,
                                  onInsertCommand: _insertPrompt,
                                  onOpenHistory: _openProjectHistory,
                                  onOpenSettings: _openSettingsDialog,
                                  onOpenPlugins: _openPluginManagerDialog,
                                  onRefresh: _loadWorkspacePanels,
                                  settings: _settings,
                                ),
                              ),
                            if (showLeft)
                              _SidebarResizeHandle(
                                onDragDelta: (delta) {
                                  setState(() {
                                    _leftSidebarWidth =
                                        (_leftSidebarWidth + delta)
                                            .clamp(_minLeftSidebarWidth,
                                                maxSidebarWidth)
                                            .toDouble();
                                  });
                                },
                                onReset: () {
                                  setState(() {
                                    _leftSidebarWidth =
                                        _defaultLeftSidebarWidth.clamp(
                                      _minLeftSidebarWidth,
                                      maxSidebarWidth,
                                    );
                                  });
                                },
                              ),
                            Expanded(
                              child: Column(
                                children: [
                                  Expanded(child: _buildConversation()),
                                  _Composer(
                                    controller: _inputController,
                                    focusNode: _focusNode,
                                    busy: _busy,
                                    session: _session,
                                    permissionMode: _activePermissionMode,
                                    contextWindow: _context,
                                    status: _status,
                                    todos: _activeTodoPopupTodos,
                                    attachments: _pendingAttachments,
                                    queuedInputs: _queuedInputs,
                                    dropActive: _attachmentDropActive,
                                    onInsertQuickPrompt: _insertPrompt,
                                    onPickAttachments: _pickAttachments,
                                    onFilesDropped: _addAttachmentFiles,
                                    onRemoveAttachment: _removeAttachment,
                                    onRemoveQueuedInput: _removeQueuedInput,
                                    onDropActiveChanged:
                                        _setAttachmentDropActive,
                                    onSelectPermissionMode: _setPermissionMode,
                                    onStopTurn: _stopActiveChatTurn,
                                    onSubmit: _sendCurrentInput,
                                  ),
                                ],
                              ),
                            ),
                            if (showRight)
                              _SidebarResizeHandle(
                                onDragDelta: (delta) {
                                  setState(() {
                                    _rightPanelWidth =
                                        (_rightPanelWidth - delta)
                                            .clamp(_minRightPanelWidth,
                                                maxRightPanelWidth)
                                            .toDouble();
                                  });
                                },
                                onReset: () {
                                  setState(() {
                                    _rightPanelWidth =
                                        _defaultRightPanelWidth.clamp(
                                      _minRightPanelWidth,
                                      maxRightPanelWidth,
                                    );
                                  });
                                },
                              ),
                            if (showRight)
                              SizedBox(
                                width: rightPanelWidth,
                                child: _ReviewPanel(
                                  diff: _diff,
                                  todos: _visibleTodos,
                                  mode: _reviewMode,
                                  onModeChanged: (mode) {
                                    setState(() {
                                      _reviewMode = mode;
                                    });
                                  },
                                  onRefresh: _refreshDiff,
                                ),
                              ),
                          ],
                        ),
                      ),
                      if (_terminalVisible)
                        Positioned(
                          left: 16,
                          right: 16,
                          bottom: 16,
                          height: terminalHeight,
                          child: _TerminalPanel(
                            terminals: _embeddedTerminals,
                            activeTerminalId: _activeEmbeddedTerminal?.id,
                            onSelectTerminal: (id) {
                              setState(() {
                                _activeEmbeddedTerminalId = id;
                              });
                            },
                            onCreateTerminal: _createTerminal,
                            onClear: _clearActiveTerminalHistory,
                            onClose: () {
                              setState(() {
                                _terminalVisible = false;
                              });
                            },
                          ),
                        ),
                      if (_developerLogsVisible)
                        Positioned(
                          left: 16,
                          right: 16,
                          bottom: 16,
                          height: terminalHeight,
                          child: _DeveloperLogsPanel(
                            logs: _developerLogs,
                            sources: _developerLogSources,
                            error: _developerLogsError,
                            loading: _developerLogsLoading,
                            onRefresh: () => _refreshDeveloperLogs(),
                            onClose: () => _setDeveloperLogsVisible(false),
                          ),
                        ),
                    ],
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildConversation() {
    if (_messages.isEmpty) {
      return Container(
        color: _surface,
        child: const Center(
          child: Text(
            'Start a TasteCode turn or run a slash command.',
            style: TextStyle(color: _muted),
          ),
        ),
      );
    }
    return Container(
      color: _surface,
      child: ListView.builder(
        controller: _scrollController,
        padding: const EdgeInsets.fromLTRB(24, 26, 24, 18),
        itemCount: _messages.length,
        itemBuilder: (context, index) {
          return Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 850),
              child: _MessageView(
                message: _messages[index],
                onAnswerAsk: _answerAsk,
              ),
            ),
          );
        },
      ),
    );
  }
}

double _sidebarMaxWidth(double viewportWidth, {required bool showRight}) {
  final reservedForMain = showRight ? 860.0 : 360.0;
  final available = viewportWidth - reservedForMain;
  if (available < _minLeftSidebarWidth) {
    return _minLeftSidebarWidth;
  }
  return available.clamp(_minLeftSidebarWidth, _maxLeftSidebarWidth).toDouble();
}

double _rightPanelMaxWidth(
  double viewportWidth, {
  required bool showLeft,
  required double leftSidebarWidth,
}) {
  final leftFootprint = showLeft ? leftSidebarWidth + 8.0 : 0.0;
  final available = viewportWidth - leftFootprint - 8.0 - 320.0;
  if (available < _minRightPanelWidth) {
    return _minRightPanelWidth;
  }
  return available.clamp(_minRightPanelWidth, _maxRightPanelWidth).toDouble();
}

class _Header extends StatelessWidget {
  const _Header({
    required this.session,
    required this.title,
    required this.projectName,
    required this.diff,
    required this.status,
    required this.apiBaseUrl,
    required this.leftSidebarVisible,
    required this.rightPanelVisible,
    required this.terminalVisible,
    required this.developerLogsVisible,
    required this.onToggleLeftSidebar,
    required this.onToggleReviewPanel,
    required this.onNewChat,
    required this.onRefreshWorkspace,
    required this.onPrepareCommit,
    required this.onToggleTerminal,
    required this.onToggleDeveloperLogs,
  });

  final RuntimeSession? session;
  final String title;
  final String projectName;
  final RuntimeDiff? diff;
  final String status;
  final String apiBaseUrl;
  final bool leftSidebarVisible;
  final bool rightPanelVisible;
  final bool terminalVisible;
  final bool developerLogsVisible;
  final VoidCallback onToggleLeftSidebar;
  final VoidCallback onToggleReviewPanel;
  final VoidCallback onNewChat;
  final Future<void> Function() onRefreshWorkspace;
  final VoidCallback onPrepareCommit;
  final VoidCallback onToggleTerminal;
  final VoidCallback onToggleDeveloperLogs;

  @override
  Widget build(BuildContext context) {
    final totals = _diffTotals(diff);
    final width = MediaQuery.sizeOf(context).width;
    final compact = width < 900;
    final narrow = width < 700;
    return Container(
      height: 50,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: const BoxDecoration(
        color: _surface,
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Row(
        children: [
          _HeaderIconButton(
            tooltip: 'Toggle sidebar',
            icon: leftSidebarVisible
                ? Icons.view_sidebar
                : Icons.view_sidebar_outlined,
            selected: leftSidebarVisible,
            onPressed: onToggleLeftSidebar,
          ),
          if (!narrow) ...[
            const SizedBox(width: 10),
            const Icon(Icons.arrow_back, size: 18, color: _muted),
            const SizedBox(width: 10),
            const Icon(Icons.arrow_forward, size: 18, color: Color(0xff6f7787)),
            const SizedBox(width: 16),
            Container(
              decoration: const BoxDecoration(),
              child: InkWell(
                borderRadius: BorderRadius.circular(14),
                onTap: onRefreshWorkspace,
                child: Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 13, vertical: 6),
                  decoration: BoxDecoration(
                    color: _yellow,
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: const Text(
                    'Update',
                    style: TextStyle(
                      color: Color(0xff171c28),
                      fontWeight: FontWeight.w800,
                      fontSize: 12,
                    ),
                  ),
                ),
              ),
            ),
            const SizedBox(width: 18),
          ] else
            const SizedBox(width: 10),
          Expanded(
            child: Row(
              children: [
                Flexible(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 15,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
                if (!narrow) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      projectName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  const Icon(Icons.more_horiz, size: 18, color: _muted),
                ],
              ],
            ),
          ),
          if (!compact) ...[
            _HeaderIconButton(
              tooltip: 'New chat',
              icon: Icons.play_arrow_outlined,
              onPressed: onNewChat,
            ),
            const SizedBox(width: 8),
            _ModelMenu(model: session?.model ?? 'model'),
            const SizedBox(width: 8),
            _CommitButton(onPressed: onPrepareCommit),
            const SizedBox(width: 8),
          ],
          _HeaderIconButton(
            tooltip: terminalVisible ? 'Hide terminal' : 'Show terminal',
            icon: terminalVisible ? Icons.keyboard_hide : Icons.terminal,
            onPressed: onToggleTerminal,
          ),
          const SizedBox(width: 8),
          _HeaderIconButton(
            tooltip:
                developerLogsVisible ? 'Hide developer logs' : 'Developer logs',
            icon: Icons.bug_report_outlined,
            selected: developerLogsVisible,
            onPressed: onToggleDeveloperLogs,
          ),
          if (!compact) ...[
            const SizedBox(width: 8),
            _HeaderIconButton(
              tooltip: apiBaseUrl,
              icon: Icons.folder_open_outlined,
              onPressed: () {},
            ),
            const SizedBox(width: 8),
            _DiffBadge(totals: totals),
            const SizedBox(width: 8),
            _HeaderIconButton(
              tooltip: 'Toggle review panel',
              icon: rightPanelVisible
                  ? Icons.vertical_split
                  : Icons.vertical_split_outlined,
              selected: rightPanelVisible,
              onPressed: onToggleReviewPanel,
            ),
          ],
        ],
      ),
    );
  }
}

class _HeaderIconButton extends StatelessWidget {
  const _HeaderIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
    this.selected = false,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onPressed,
        child: Container(
          width: 30,
          height: 30,
          decoration: BoxDecoration(
            color: selected ? const Color(0x1ff0d35a) : Colors.transparent,
            borderRadius: BorderRadius.circular(10),
          ),
          child: Icon(icon, size: 18, color: selected ? _yellow : _muted),
        ),
      ),
    );
  }
}

class _ModelMenu extends StatelessWidget {
  const _ModelMenu({required this.model});

  final String model;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 30,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: _surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.code, size: 15, color: _yellow),
          const SizedBox(width: 6),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 84),
            child: Text(
              model,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _text, fontSize: 12),
            ),
          ),
          const SizedBox(width: 4),
          const Icon(Icons.expand_more, size: 15, color: _muted),
        ],
      ),
    );
  }
}

class _CommitButton extends StatelessWidget {
  const _CommitButton({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onPressed,
      child: Container(
        height: 30,
        padding: const EdgeInsets.symmetric(horizontal: 12),
        decoration: BoxDecoration(
          color: _surface,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: _line),
        ),
        child: const Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.tune, size: 16, color: _text),
            SizedBox(width: 7),
            Text(
              'Commit',
              style: TextStyle(color: _text, fontWeight: FontWeight.w700),
            ),
            SizedBox(width: 4),
            Icon(Icons.expand_more, size: 15, color: _muted),
          ],
        ),
      ),
    );
  }
}

class _DiffBadge extends StatelessWidget {
  const _DiffBadge({required this.totals});

  final _DiffTotals totals;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 30,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(10),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            '+${totals.added}',
            style: const TextStyle(color: _green, fontWeight: FontWeight.w800),
          ),
          const SizedBox(width: 4),
          Text(
            '-${totals.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w800),
          ),
          const SizedBox(width: 7),
          const Icon(Icons.vertical_split_outlined, size: 16, color: _muted),
        ],
      ),
    );
  }
}

class _MessageView extends StatelessWidget {
  const _MessageView({
    required this.message,
    required this.onAnswerAsk,
  });

  final ChatMessage message;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;

  @override
  Widget build(BuildContext context) {
    final isUser = message.role == MessageRole.user;
    final now = DateTime.now();
    final turnSummary = message.turnDone && message.tools.isNotEmpty
        ? buildTurnToolSummary(message.tools.values.toList())
        : null;
    if (isUser) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Align(
          alignment: Alignment.centerRight,
          child: Container(
            constraints: const BoxConstraints(maxWidth: 620),
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            decoration: BoxDecoration(
              color: _softGrey,
              borderRadius: BorderRadius.circular(14),
            ),
            child: SelectableText(
              message.text,
              style: const TextStyle(color: _text, height: 1.35),
            ),
          ),
        ),
      );
    }
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(vertical: 18),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _AssistantTurnStatusLine(message: message, now: now),
          if (message.displayElements.isNotEmpty) ...[
            const SizedBox(height: 10),
            ..._buildConversationElementWidgets(
              message.displayElements,
              onAnswerAsk: onAnswerAsk,
            ),
          ],
          if (turnSummary != null && turnSummary.hasChanges) ...[
            const SizedBox(height: 12),
            _TurnSummaryCard(summary: turnSummary),
          ],
        ],
      ),
    );
  }
}

class _AssistantTurnStatusLine extends StatelessWidget {
  const _AssistantTurnStatusLine({
    required this.message,
    required this.now,
  });

  final ChatMessage message;
  final DateTime now;

  @override
  Widget build(BuildContext context) {
    final label = assistantTurnStatusLabel(message, now);
    final active = !message.turnDone;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (active) ...[
          const SizedBox(
            width: 13,
            height: 13,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              valueColor: AlwaysStoppedAnimation(_blue),
            ),
          ),
          const SizedBox(width: 8),
        ] else ...[
          const Icon(Icons.check_circle_outline, size: 14, color: _muted),
          const SizedBox(width: 7),
        ],
        Text(
          label,
          style: const TextStyle(
            color: _muted,
            fontSize: 12,
            fontWeight: FontWeight.w600,
          ),
        ),
      ],
    );
  }
}

List<Widget> _buildConversationElementWidgets(
  List<ConversationElement> elements, {
  required Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk,
}) {
  final widgets = <Widget>[];
  final toolBuffer = <RuntimeTool>[];

  void addGap() {
    if (widgets.isNotEmpty) {
      widgets.add(const SizedBox(height: 12));
    }
  }

  void flushTools() {
    if (toolBuffer.isEmpty) {
      return;
    }
    addGap();
    widgets.add(_ToolCallSection(
      tools: List<RuntimeTool>.unmodifiable(toolBuffer),
      showHeader: false,
    ));
    toolBuffer.clear();
  }

  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        flushTools();
        final text = element.text;
        if (text.trim().isEmpty) {
          continue;
        }
        addGap();
        widgets.add(SelectableText(
          text,
          style: const TextStyle(color: _text, height: 1.55, fontSize: 15),
        ));
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          toolBuffer.add(tool);
        }
        break;
      case ConversationElementKind.ask:
        flushTools();
        final ask = element.ask;
        if (ask != null) {
          addGap();
          widgets.add(_AskPromptView(ask: ask, onAnswer: onAnswerAsk));
        }
        break;
    }
  }
  flushTools();
  return widgets;
}

class _TurnSummaryCard extends StatelessWidget {
  const _TurnSummaryCard({required this.summary});

  final TurnToolSummary summary;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
      decoration: BoxDecoration(
        color: const Color(0x18f0d35a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x33f0d35a)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 10,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              const Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(Icons.difference_outlined, size: 14, color: _yellow),
                  SizedBox(width: 6),
                  Text(
                    'Files changed',
                    style: TextStyle(
                      color: _yellow,
                      fontWeight: FontWeight.w900,
                      fontSize: 12,
                    ),
                  ),
                ],
              ),
              _InlineSummaryStat(
                label: 'files',
                value: '${summary.changedFiles.length}',
                color: _yellow,
              ),
              if (summary.added > 0)
                _InlineSummaryStat(
                  label: 'added',
                  value: '+${summary.added}',
                  color: _green,
                ),
              if (summary.removed > 0)
                _InlineSummaryStat(
                  label: 'removed',
                  value: '-${summary.removed}',
                  color: _red,
                ),
            ],
          ),
          const SizedBox(height: 8),
          Column(
            children: [
              for (final file in summary.changedFiles.take(8))
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          file.path,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            color: _text,
                            fontSize: 12,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: _green,
                          fontSize: 12,
                          fontWeight: FontWeight.w900,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: _red,
                          fontSize: 12,
                          fontWeight: FontWeight.w900,
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _InlineSummaryStat extends StatelessWidget {
  const _InlineSummaryStat({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      '$label $value',
      style: TextStyle(
        color: color,
        fontSize: 11,
        fontWeight: FontWeight.w800,
      ),
    );
  }
}

class _SummaryPill extends StatelessWidget {
  const _SummaryPill({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      '$label $value',
      style: TextStyle(
        color: color,
        fontSize: 11,
        fontWeight: FontWeight.w800,
      ),
    );
  }
}

class _ToolCallSection extends StatelessWidget {
  const _ToolCallSection({
    required this.tools,
    this.showHeader = true,
  });

  final List<RuntimeTool> tools;
  final bool showHeader;

  @override
  Widget build(BuildContext context) {
    final groups = groupToolDisplayItems(tools);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (showHeader)
          Padding(
            padding: const EdgeInsets.fromLTRB(2, 0, 2, 6),
            child: Row(
              children: [
                const Expanded(
                  child: Text(
                    'Tools',
                    style: TextStyle(
                      color: _muted,
                      fontSize: 11,
                      fontWeight: FontWeight.w900,
                      letterSpacing: 0,
                    ),
                  ),
                ),
                Text(
                  '${groups.length} steps',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
          ),
        for (final group in groups)
          Padding(
            padding: const EdgeInsets.only(bottom: 4),
            child: group.exploring
                ? _ToolActivityBlock(
                    tools: group.tools,
                    title: 'Exploring',
                    icon: Icons.explore_outlined,
                  )
                : group.activity
                    ? _ToolActivityBlock(
                        tools: group.tools,
                        title: 'Activity',
                        icon: Icons.extension_outlined,
                      )
                    : _ToolRow(tool: group.tools.first),
          ),
      ],
    );
  }
}

class _ToolActivityBlock extends StatefulWidget {
  const _ToolActivityBlock({
    required this.tools,
    required this.title,
    required this.icon,
  });

  final List<RuntimeTool> tools;
  final String title;
  final IconData icon;

  @override
  State<_ToolActivityBlock> createState() => _ToolActivityBlockState();
}

class _ToolActivityBlockState extends State<_ToolActivityBlock> {
  static const _rowHeight = 24.0;
  static const _collapsedHeight = 92.0;

  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tools = widget.tools;
    final running = tools.where((tool) => tool.running).length;
    final failed = tools.where((tool) => tool.isError).length;
    final statusColor = failed > 0
        ? _red
        : running > 0
            ? _blue
            : _muted;
    final labels = tools.map(activityToolLabel).where((label) {
      return label.trim().isNotEmpty;
    }).toList();
    final naturalHeight = tools.length * _rowHeight;
    final overflows = naturalHeight > _collapsedHeight;
    final visibleFactor =
        !_expanded && overflows ? _collapsedHeight / naturalHeight : 1.0;
    final metaParts = <String>[
      '${tools.length} tools',
      if (labels.isNotEmpty) labels.take(3).join(' · '),
    ];
    if (labels.length > 3) {
      metaParts.add('+${labels.length - 3}');
    }
    return InkWell(
      onTap: () {
        if (!overflows) {
          return;
        }
        setState(() {
          _expanded = !_expanded;
        });
      },
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(widget.icon, size: 15, color: statusColor),
                const SizedBox(width: 8),
                Text(
                  widget.title,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 12,
                    fontWeight: FontWeight.w900,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    metaParts.join(' · '),
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _muted, fontSize: 11),
                  ),
                ),
                if (running > 0 || failed > 0) ...[
                  const SizedBox(width: 8),
                  Text(
                    failed > 0 ? 'failed' : 'running',
                    style: TextStyle(
                      color: statusColor,
                      fontSize: 10,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                ],
                if (overflows) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: _muted,
                  ),
                ],
              ],
            ),
            if (tools.isNotEmpty) ...[
              const SizedBox(height: 6),
              AnimatedSize(
                duration: const Duration(milliseconds: 220),
                curve: Curves.easeOutCubic,
                alignment: Alignment.topCenter,
                child: ShaderMask(
                  blendMode: BlendMode.dstIn,
                  shaderCallback: (bounds) {
                    if (_expanded || !overflows) {
                      return const LinearGradient(
                        colors: [Colors.white, Colors.white],
                      ).createShader(bounds);
                    }
                    return const LinearGradient(
                      begin: Alignment.topCenter,
                      end: Alignment.bottomCenter,
                      colors: [
                        Colors.white,
                        Colors.white,
                        Colors.transparent,
                      ],
                      stops: [0, 0.72, 1],
                    ).createShader(bounds);
                  },
                  child: ClipRect(
                    child: Align(
                      alignment: Alignment.topCenter,
                      heightFactor: visibleFactor,
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          for (final tool in tools)
                            SizedBox(
                              height: _rowHeight,
                              child: _ActivityToolLine(tool: tool),
                            ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ActivityToolLine extends StatelessWidget {
  const _ActivityToolLine({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final statusColor = tool.isError
        ? _red
        : tool.running
            ? _blue
            : _muted;
    return Row(
      children: [
        Icon(toolIcon(tool.name, tool.input), size: 13, color: statusColor),
        const SizedBox(width: 7),
        Expanded(
          child: Text(
            activityToolLabel(tool),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: _muted,
              fontSize: 11,
              fontWeight: FontWeight.w400,
            ),
          ),
        ),
        if (tool.running || tool.isError) ...[
          const SizedBox(width: 8),
          Text(
            tool.running ? 'running' : 'failed',
            style: TextStyle(
              color: statusColor,
              fontSize: 10,
              fontWeight: FontWeight.w800,
            ),
          ),
        ],
      ],
    );
  }
}

class _ToolRow extends StatefulWidget {
  const _ToolRow({required this.tool});

  final RuntimeTool tool;

  @override
  State<_ToolRow> createState() => _ToolRowState();
}

class _ToolRowState extends State<_ToolRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tool = widget.tool;
    final summary = buildToolLineSummary(tool);
    final statusColor = tool.isError
        ? _red
        : tool.running
            ? _blue
            : _muted;
    final titleColor = tool.isError || tool.running ? statusColor : _text;
    final hasDetails =
        tool.input.trim().isNotEmpty || tool.output.trim().isNotEmpty;
    return InkWell(
      onTap: !hasDetails
          ? null
          : () {
              setState(() {
                _expanded = !_expanded;
              });
            },
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(toolIcon(tool.name, tool.input),
                    size: 15, color: statusColor),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    summary.title,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: titleColor,
                      fontSize: 12,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                ),
                if (summary.meta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      summary.meta,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
                    ),
                  ),
                ],
                if (summary.added > 0) ...[
                  const SizedBox(width: 6),
                  _ToolDeltaChip(
                    value: '+${summary.added}',
                    color: _green,
                  ),
                ],
                if (summary.removed > 0) ...[
                  const SizedBox(width: 4),
                  _ToolDeltaChip(
                    value: '-${summary.removed}',
                    color: _red,
                  ),
                ],
                if (tool.running || tool.isError) ...[
                  const SizedBox(width: 8),
                  Text(
                    tool.running ? 'running' : 'failed',
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: statusColor,
                      fontSize: 10,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                ] else ...[
                  const SizedBox(width: 8),
                  Container(
                    width: 6,
                    height: 6,
                    decoration: const BoxDecoration(
                      color: Color(0xff6f7787),
                      shape: BoxShape.circle,
                    ),
                  ),
                ],
                const SizedBox(width: 4),
                Icon(
                  _expanded
                      ? Icons.keyboard_arrow_up
                      : Icons.keyboard_arrow_down,
                  size: 16,
                  color: _muted,
                ),
              ],
            ),
            if (_expanded) ...[
              const SizedBox(height: 8),
              _CompactToolDetail(
                tool: tool,
                summary: summary,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ToolDeltaChip extends StatelessWidget {
  const _ToolDeltaChip({required this.value, required this.color});

  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      value,
      style: TextStyle(
        color: color,
        fontSize: 10,
        fontWeight: FontWeight.w900,
      ),
    );
  }
}

class _CompactToolDetail extends StatelessWidget {
  const _CompactToolDetail({
    required this.tool,
    required this.summary,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;

  @override
  Widget build(BuildContext context) {
    final details = buildToolFriendlyDetails(tool)
        .map((detail) => ToolFriendlyDetail(
              label: detail.label,
              value: previewText(detail.value, max: 260),
              isError: detail.isError,
            ))
        .where((detail) => detail.value.trim().isNotEmpty)
        .take(6)
        .toList();
    final patchLines = extractToolPatchPreviewLines(tool).take(8).toList();
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(8, 6, 8, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (patchLines.isNotEmpty) ...[
            for (final line in patchLines) _PatchPreviewLine(line: line),
            const SizedBox(height: 8),
          ],
          for (final detail in details)
            _ShortDetailLine(
              label: detail.label,
              value: detail.value,
              color: detail.isError ? _red : _muted,
            ),
          Row(
            children: [
              TextButton.icon(
                onPressed: () => showToolFullDetailDialog(context, tool),
                icon: const Icon(Icons.open_in_full, size: 14),
                label: const Text('Full detail'),
              ),
              const SizedBox(width: 8),
              TextButton.icon(
                onPressed: () => copyToolFullData(context, tool),
                icon: const Icon(Icons.copy, size: 14),
                label: const Text('Copy details'),
              ),
              const Spacer(),
              if (summary.filePath.isNotEmpty)
                Flexible(
                  child: Text(
                    summary.filePath,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    textAlign: TextAlign.end,
                    style: const TextStyle(color: _muted, fontSize: 10),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _PatchPreviewLine extends StatelessWidget {
  const _PatchPreviewLine({required this.line});

  final String line;

  @override
  Widget build(BuildContext context) {
    final added = line.startsWith('+');
    final removed = line.startsWith('-');
    final color = added
        ? _green
        : removed
            ? _red
            : _muted;
    final background = added
        ? const Color(0x1c83d982)
        : removed
            ? const Color(0x22ff6b8a)
            : Colors.transparent;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 2),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: added || removed
          ? BoxDecoration(
              color: background,
              borderRadius: BorderRadius.circular(5),
            )
          : null,
      child: Text(
        line,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: 11,
          height: 1.25,
          fontFamily: 'monospace',
          fontWeight: added || removed ? FontWeight.w800 : FontWeight.w500,
        ),
      ),
    );
  }
}

class _ShortDetailLine extends StatelessWidget {
  const _ShortDetailLine({
    required this.label,
    required this.value,
    this.color = _muted,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 64,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: _muted,
                fontSize: 10,
                fontWeight: FontWeight.w900,
              ),
            ),
          ),
          const SizedBox(height: 6),
          Expanded(
            child: SelectableText(
              value,
              maxLines: 3,
              style: TextStyle(
                color: color,
                fontSize: 11,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _AskPromptView extends StatefulWidget {
  const _AskPromptView({
    required this.ask,
    required this.onAnswer,
  });

  final RuntimeAsk ask;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswer;

  @override
  State<_AskPromptView> createState() => _AskPromptViewState();
}

class _AskPromptViewState extends State<_AskPromptView> {
  final _controller = TextEditingController();
  final _selected = <String>{};

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ask = widget.ask;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softBlue,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x667dd3fc)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            ask.answered ? 'Answered: ${ask.answer}' : ask.question,
            style: const TextStyle(
              color: _text,
              fontWeight: FontWeight.w800,
            ),
          ),
          if (ask.error != null) ...[
            const SizedBox(height: 6),
            Text(ask.error!, style: const TextStyle(color: _red)),
          ],
          if (!ask.answered) ...[
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final option in ask.options)
                  ChoiceChip(
                    label: Text(option),
                    selected: _selected.contains(option),
                    onSelected: (_) {
                      if (ask.multiple) {
                        setState(() {
                          if (_selected.contains(option)) {
                            _selected.remove(option);
                          } else {
                            _selected.add(option);
                          }
                        });
                      } else {
                        widget.onAnswer(ask, option);
                      }
                    },
                  ),
                if (ask.multiple && _selected.isNotEmpty)
                  FilledButton.icon(
                    onPressed: () => widget.onAnswer(ask, _selected.join(', ')),
                    icon: const Icon(Icons.check),
                    label: const Text('Submit'),
                  ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: TextField(
                    controller: _controller,
                    minLines: 1,
                    maxLines: 3,
                    decoration: const InputDecoration(
                      hintText: 'Type an answer',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                    onSubmitted: (value) => widget.onAnswer(ask, value),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  tooltip: 'Submit answer',
                  onPressed: () => widget.onAnswer(ask, _controller.text),
                  icon: const Icon(Icons.send),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _ProjectSidebar extends StatelessWidget {
  const _ProjectSidebar({
    required this.projects,
    required this.history,
    required this.projectHistoryExpanded,
    required this.searchController,
    required this.searchFocusNode,
    required this.searchQuery,
    required this.onSearchChanged,
    required this.onNewChat,
    required this.onAddProject,
    required this.onOpenProject,
    required this.onRevealProject,
    required this.onToggleProjectHistory,
    required this.onInsertCommand,
    required this.onOpenHistory,
    required this.onOpenSettings,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.settings,
  });

  final List<SidebarProject> projects;
  final List<ProjectChatHistoryItem> history;
  final bool projectHistoryExpanded;
  final TextEditingController searchController;
  final FocusNode searchFocusNode;
  final String searchQuery;
  final ValueChanged<String> onSearchChanged;
  final VoidCallback onNewChat;
  final VoidCallback onAddProject;
  final ValueChanged<SidebarProject> onOpenProject;
  final ValueChanged<SidebarProject> onRevealProject;
  final VoidCallback onToggleProjectHistory;
  final ValueChanged<String> onInsertCommand;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final VoidCallback onOpenSettings;
  final Future<void> Function() onOpenPlugins;
  final Future<void> Function() onRefresh;
  final RuntimeSettings? settings;

  @override
  Widget build(BuildContext context) {
    final query = searchQuery.trim().toLowerCase();
    final filteredHistory = query.isEmpty
        ? history
        : history.where((item) {
            return item.title.toLowerCase().contains(query) ||
                item.preview.toLowerCase().contains(query);
          }).toList();
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(right: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              children: [
                _SidebarAction(
                  icon: Icons.edit_square,
                  label: 'New chat',
                  onTap: onNewChat,
                ),
                _SidebarAction(
                  icon: Icons.search,
                  label: 'Search',
                  onTap: () => searchFocusNode.requestFocus(),
                ),
                _SidebarAction(
                  icon: Icons.grid_view_rounded,
                  label: 'Plugins',
                  onTap: () => unawaited(onOpenPlugins()),
                ),
                _SidebarAction(
                  icon: Icons.settings_outlined,
                  label: 'Settings',
                  onTap: onOpenSettings,
                ),
                const SizedBox(height: 12),
                _SidebarSearchField(
                  controller: searchController,
                  focusNode: searchFocusNode,
                  onChanged: onSearchChanged,
                ),
                const SizedBox(height: 12),
                _QuickCommandGrid(onInsertCommand: onInsertCommand),
                const SizedBox(height: 24),
                _SidebarSectionHeader(
                  title: 'Projects',
                  onRefresh: onRefresh,
                  onAdd: onAddProject,
                ),
                for (final project in projects)
                  _ProjectRow(
                    project: project,
                    historyExpanded: projectHistoryExpanded,
                    onTap: () => onOpenProject(project),
                    onRevealInFinder: () => onRevealProject(project),
                    onDoubleTap: project.active
                        ? onToggleProjectHistory
                        : () => onOpenProject(project),
                  ),
                const SizedBox(height: 12),
                if (projectHistoryExpanded) ...[
                  if (history.isEmpty || filteredHistory.isEmpty)
                    Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 6, vertical: 4),
                      child: Text(
                        history.isEmpty
                            ? 'No project chat history yet.'
                            : 'No matching project chats.',
                        style: const TextStyle(color: _muted, fontSize: 13),
                      ),
                    )
                  else
                    for (final item in filteredHistory)
                      _ProjectHistoryRow(item: item, onTap: onOpenHistory),
                ],
                const SizedBox(height: 24),
                _SidebarSectionHeader(
                  title: 'Chats',
                  onAdd: onNewChat,
                ),
                InkWell(
                  borderRadius: BorderRadius.circular(10),
                  onTap: onNewChat,
                  child: const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 6, vertical: 8),
                    child: Row(
                      children: [
                        Icon(Icons.add_comment_outlined,
                            size: 17, color: _muted),
                        SizedBox(width: 8),
                        Text(
                          'Create new chat',
                          style: TextStyle(color: _muted, fontSize: 13),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
          _SettingsFooter(
            settings: settings,
            onOpenSettings: onOpenSettings,
          ),
        ],
      ),
    );
  }
}

class _SettingsFooter extends StatelessWidget {
  const _SettingsFooter({
    required this.settings,
    required this.onOpenSettings,
  });

  final RuntimeSettings? settings;
  final VoidCallback onOpenSettings;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onOpenSettings,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 14),
          child: Row(
            children: [
              const Icon(Icons.settings_outlined, size: 18, color: _text),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Settings',
                  style: TextStyle(color: _text, fontWeight: FontWeight.w700),
                ),
              ),
              Text(
                settings == null
                    ? 'Load'
                    : '${settings!.webUI.host}:${settings!.webUI.port}',
                style: const TextStyle(color: _muted, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SettingsDialog extends StatefulWidget {
  const _SettingsDialog({
    required this.settings,
    required this.permissionMode,
    required this.onReload,
    required this.onSaveWebUI,
    required this.onSavePermissionMode,
  });

  final RuntimeSettings? settings;
  final String permissionMode;
  final Future<void> Function() onReload;
  final Future<void> Function(WebUISettings) onSaveWebUI;
  final Future<void> Function(String) onSavePermissionMode;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  late final TextEditingController _hostController;
  late final TextEditingController _portController;
  late final TextEditingController _readHeaderTimeoutController;
  late final TextEditingController _fileTreeDefaultDepthController;
  late final TextEditingController _fileTreeMaxDepthController;
  late final TextEditingController _chatHistoryLimitController;
  late String _permissionMode;
  bool _saving = false;
  String? _error;

  WebUISettings get _webUI =>
      widget.settings?.webUI ?? WebUISettings.defaults();

  @override
  void initState() {
    super.initState();
    final webUI = _webUI;
    _hostController = TextEditingController(text: webUI.host);
    _portController = TextEditingController(text: '${webUI.port}');
    _readHeaderTimeoutController =
        TextEditingController(text: '${webUI.readHeaderTimeoutMs}');
    _fileTreeDefaultDepthController =
        TextEditingController(text: '${webUI.fileTreeDefaultDepth}');
    _fileTreeMaxDepthController =
        TextEditingController(text: '${webUI.fileTreeMaxDepth}');
    _chatHistoryLimitController =
        TextEditingController(text: '${webUI.chatHistoryLimit}');
    _permissionMode = normalizePermissionMode(widget.permissionMode);
  }

  @override
  void dispose() {
    _hostController.dispose();
    _portController.dispose();
    _readHeaderTimeoutController.dispose();
    _fileTreeDefaultDepthController.dispose();
    _fileTreeMaxDepthController.dispose();
    _chatHistoryLimitController.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final host = _hostController.text.trim();
    final port = int.tryParse(_portController.text.trim());
    final timeout = int.tryParse(_readHeaderTimeoutController.text.trim());
    final defaultDepth =
        int.tryParse(_fileTreeDefaultDepthController.text.trim());
    final maxDepth = int.tryParse(_fileTreeMaxDepthController.text.trim());
    final historyLimit = int.tryParse(_chatHistoryLimitController.text.trim());
    if (host.isEmpty ||
        port == null ||
        port <= 0 ||
        timeout == null ||
        timeout <= 0 ||
        defaultDepth == null ||
        defaultDepth < 0 ||
        maxDepth == null ||
        maxDepth < defaultDepth ||
        historyLimit == null ||
        historyLimit <= 0) {
      setState(() {
        _error =
            'Enter a host, positive port/timeout/history limit, and max depth >= default depth.';
      });
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget.onSavePermissionMode(_permissionMode);
      await widget.onSaveWebUI(WebUISettings(
        host: host,
        port: port,
        readHeaderTimeoutMs: timeout,
        fileTreeDefaultDepth: defaultDepth,
        fileTreeMaxDepth: maxDepth,
        chatHistoryLimit: historyLimit,
      ));
      if (mounted) Navigator.of(context).pop();
    } catch (error) {
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('TasteCode settings', style: TextStyle(color: _text)),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Align(
                alignment: Alignment.centerLeft,
                child: Text('Permission mode',
                    style:
                        TextStyle(color: _text, fontWeight: FontWeight.w700)),
              ),
              const SizedBox(height: 10),
              _PermissionModeSelector(
                value: _permissionMode,
                onChanged: (value) {
                  setState(() {
                    _permissionMode = value;
                  });
                },
              ),
              const SizedBox(height: 18),
              const Align(
                alignment: Alignment.centerLeft,
                child: Text('Web UI / Mac app bridge',
                    style:
                        TextStyle(color: _text, fontWeight: FontWeight.w700)),
              ),
              const SizedBox(height: 12),
              _SettingsTextField(label: 'Host', controller: _hostController),
              _SettingsTextField(
                  label: 'Port',
                  controller: _portController,
                  keyboardType: TextInputType.number),
              _SettingsTextField(
                  label: 'Read header timeout (ms)',
                  controller: _readHeaderTimeoutController,
                  keyboardType: TextInputType.number),
              _SettingsTextField(
                  label: 'File tree default depth',
                  controller: _fileTreeDefaultDepthController,
                  keyboardType: TextInputType.number),
              _SettingsTextField(
                  label: 'File tree max depth',
                  controller: _fileTreeMaxDepthController,
                  keyboardType: TextInputType.number),
              _SettingsTextField(
                  label: 'Chat history limit',
                  controller: _chatHistoryLimitController,
                  keyboardType: TextInputType.number),
              if (_error != null) ...[
                const SizedBox(height: 8),
                Align(
                    alignment: Alignment.centerLeft,
                    child: Text(_error!,
                        style: const TextStyle(color: _red, fontSize: 12))),
              ],
              const SizedBox(height: 8),
              const Text(
                'Host/port changes apply the next time the runtime web server starts. Panel limits apply immediately.',
                style: TextStyle(color: _muted, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
            onPressed: _saving ? null : () => widget.onReload(),
            child: const Text('Reload')),
        TextButton(
            onPressed: _saving ? null : () => Navigator.of(context).pop(),
            child: const Text('Cancel')),
        FilledButton(
            onPressed: _saving ? null : _save,
            child: Text(_saving ? 'Saving…' : 'Save')),
      ],
    );
  }
}

class _SettingsTextField extends StatelessWidget {
  const _SettingsTextField(
      {required this.label, required this.controller, this.keyboardType});

  final String label;
  final TextEditingController controller;
  final TextInputType? keyboardType;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: TextField(
        controller: controller,
        keyboardType: keyboardType,
        style: const TextStyle(color: _text),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: const TextStyle(color: _muted),
          enabledBorder:
              const OutlineInputBorder(borderSide: BorderSide(color: _line)),
          focusedBorder:
              const OutlineInputBorder(borderSide: BorderSide(color: _blue)),
        ),
      ),
    );
  }
}

class _PermissionModeSelector extends StatelessWidget {
  const _PermissionModeSelector({
    required this.value,
    required this.onChanged,
  });

  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizePermissionMode(value);
    return Column(
      children: permissionModeOptions.map((mode) {
        final selected = normalized == mode;
        final color = permissionModeColor(mode);
        return Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Material(
            color: selected ? color.withValues(alpha: 0.12) : _softGrey,
            borderRadius: BorderRadius.circular(12),
            child: InkWell(
              borderRadius: BorderRadius.circular(12),
              onTap: () => onChanged(mode),
              child: Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(
                    color: selected ? color.withValues(alpha: 0.7) : _line,
                  ),
                ),
                child: Row(
                  children: [
                    Icon(permissionModeIcon(mode), color: color, size: 18),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            permissionModeLabel(mode),
                            style: const TextStyle(
                              color: _text,
                              fontSize: 13,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            permissionModeDescription(mode),
                            style: const TextStyle(color: _muted, fontSize: 11),
                          ),
                        ],
                      ),
                    ),
                    if (selected)
                      Icon(Icons.check_circle, color: color, size: 17),
                  ],
                ),
              ),
            ),
          ),
        );
      }).toList(),
    );
  }
}

class _SidebarResizeHandle extends StatefulWidget {
  const _SidebarResizeHandle({
    required this.onDragDelta,
    required this.onReset,
  });

  final ValueChanged<double> onDragDelta;
  final VoidCallback onReset;

  @override
  State<_SidebarResizeHandle> createState() => _SidebarResizeHandleState();
}

class _SidebarResizeHandleState extends State<_SidebarResizeHandle> {
  bool _hovered = false;
  bool _dragging = false;

  @override
  Widget build(BuildContext context) {
    final active = _hovered || _dragging;
    return MouseRegion(
      cursor: SystemMouseCursors.resizeColumn,
      onEnter: (_) {
        setState(() {
          _hovered = true;
        });
      },
      onExit: (_) {
        setState(() {
          _hovered = false;
        });
      },
      child: GestureDetector(
        behavior: HitTestBehavior.translucent,
        onHorizontalDragStart: (_) {
          setState(() {
            _dragging = true;
          });
        },
        onHorizontalDragUpdate: (details) {
          widget.onDragDelta(details.delta.dx);
        },
        onHorizontalDragEnd: (_) {
          setState(() {
            _dragging = false;
          });
        },
        onHorizontalDragCancel: () {
          setState(() {
            _dragging = false;
          });
        },
        onDoubleTap: widget.onReset,
        child: SizedBox(
          width: 8,
          child: Center(
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 100),
              width: active ? 3 : 1,
              height: double.infinity,
              margin: const EdgeInsets.symmetric(vertical: 8),
              decoration: BoxDecoration(
                color: active ? _yellow : _line,
                borderRadius: BorderRadius.circular(999),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SidebarAction extends StatelessWidget {
  const _SidebarAction({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
        child: Row(
          children: [
            Icon(icon, size: 16, color: _muted),
            const SizedBox(width: 10),
            Text(
              label,
              style: const TextStyle(
                color: _text,
                fontSize: 13,
                fontWeight: FontWeight.w400,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SidebarSearchField extends StatelessWidget {
  const _SidebarSearchField({
    required this.controller,
    required this.focusNode,
    required this.onChanged,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      focusNode: focusNode,
      minLines: 1,
      maxLines: 1,
      style: const TextStyle(color: _text, fontSize: 13),
      decoration: InputDecoration(
        isDense: true,
        hintText: 'Search project chats',
        hintStyle: const TextStyle(color: _muted, fontSize: 12),
        prefixIcon: const Icon(Icons.search, color: _muted, size: 17),
        prefixIconConstraints: const BoxConstraints(minWidth: 34),
        filled: true,
        fillColor: const Color(0xff11151f),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _yellow),
        ),
      ),
      onChanged: onChanged,
    );
  }
}

class _QuickCommandGrid extends StatelessWidget {
  const _QuickCommandGrid({required this.onInsertCommand});

  final ValueChanged<String> onInsertCommand;

  @override
  Widget build(BuildContext context) {
    const commands = [
      ('GSD map', '/gsd map'),
      ('Explore', '/gsd explore'),
      ('Debug', '/gsd debug '),
      ('Diff', '/diff'),
    ];
    return Wrap(
      spacing: 10,
      runSpacing: 4,
      children: [
        for (final command in commands)
          InkWell(
            borderRadius: BorderRadius.circular(6),
            onTap: () => onInsertCommand(command.$2),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
              child: Text(
                command.$1,
                style: const TextStyle(
                  color: _muted,
                  fontSize: 11,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

class _SidebarSectionHeader extends StatelessWidget {
  const _SidebarSectionHeader({
    required this.title,
    this.onRefresh,
    this.onAdd,
  });

  final String title;
  final Future<void> Function()? onRefresh;
  final VoidCallback? onAdd;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 4, 0, 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              title,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          if (onRefresh != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Refresh project',
              onPressed: onRefresh,
              icon: const Icon(Icons.filter_list, size: 16, color: _muted),
            ),
          ],
          if (onAdd != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Add',
              onPressed: onAdd,
              icon: const Icon(Icons.create_new_folder_outlined,
                  size: 16, color: _muted),
            ),
          ],
        ],
      ),
    );
  }
}

class _ProjectRow extends StatelessWidget {
  const _ProjectRow({
    required this.project,
    required this.historyExpanded,
    required this.onTap,
    required this.onRevealInFinder,
    required this.onDoubleTap,
  });

  final SidebarProject project;
  final bool historyExpanded;
  final VoidCallback onTap;
  final VoidCallback onRevealInFinder;
  final VoidCallback onDoubleTap;

  @override
  Widget build(BuildContext context) {
    final active = project.active;
    return Tooltip(
      message: active
          ? 'Double-click to ${historyExpanded ? 'hide' : 'show'} chat history'
          : project.path,
      child: GestureDetector(
        onDoubleTap: onDoubleTap,
        child: InkWell(
          borderRadius: BorderRadius.circular(6),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
            child: Row(
              children: [
                Icon(
                  active ? Icons.folder_open_outlined : Icons.folder_outlined,
                  size: 16,
                  color: _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    project.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
                if (project.runtime) ...[
                  const SizedBox(width: 6),
                  Icon(
                    historyExpanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    color: _muted,
                    size: 18,
                  ),
                ],
                if (project.path.trim().isNotEmpty) ...[
                  const SizedBox(width: 2),
                  Tooltip(
                    message:
                        io.Platform.isMacOS ? 'Open in Finder' : 'Open folder',
                    child: IconButton(
                      visualDensity: VisualDensity.compact,
                      constraints:
                          const BoxConstraints.tightFor(width: 26, height: 26),
                      padding: EdgeInsets.zero,
                      onPressed: onRevealInFinder,
                      icon: Icon(
                        io.Platform.isMacOS
                            ? Icons.folder_open_outlined
                            : Icons.open_in_new,
                        size: 15,
                        color: _muted,
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _AddProjectDialog extends StatefulWidget {
  const _AddProjectDialog();

  @override
  State<_AddProjectDialog> createState() => _AddProjectDialogState();
}

class _AddProjectDialogState extends State<_AddProjectDialog> {
  final _nameController = TextEditingController();
  final _pathController = TextEditingController();
  bool _choosingFolder = false;
  String? _error;

  @override
  void dispose() {
    _nameController.dispose();
    _pathController.dispose();
    super.dispose();
  }

  void _submit() {
    final path = _pathController.text.trim();
    var name = _nameController.text.trim();
    if (path.isEmpty || !path.startsWith('/')) {
      setState(() {
        _error = 'Enter an absolute project folder path.';
      });
      return;
    }
    if (name.isEmpty) {
      name = projectNameFromPath(path);
    }
    Navigator.of(context).pop(SidebarProject(name: name, path: path));
  }

  Future<void> _chooseFolder() async {
    setState(() {
      _choosingFolder = true;
      _error = null;
    });
    try {
      final path = await getDirectoryPath(confirmButtonText: 'Open Project');
      if (!mounted) {
        return;
      }
      if (path == null || path.trim().isEmpty) {
        setState(() {
          _choosingFolder = false;
        });
        return;
      }
      _pathController.text = path;
      if (_nameController.text.trim().isEmpty) {
        _nameController.text = projectNameFromPath(path);
      }
      setState(() {
        _choosingFolder = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _choosingFolder = false;
        _error = 'Unable to open folder picker: $error';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('Add project', style: TextStyle(color: _text)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: _pathController,
              autofocus: true,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Folder path',
                hintText: '/Users/dev/workspace/my-project',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            const SizedBox(height: 8),
            Align(
              alignment: Alignment.centerLeft,
              child: OutlinedButton.icon(
                onPressed: _choosingFolder ? null : _chooseFolder,
                icon: Icon(
                  io.Platform.isMacOS
                      ? Icons.folder_open_outlined
                      : Icons.folder_outlined,
                  size: 16,
                ),
                label: Text(_choosingFolder
                    ? 'Opening...'
                    : io.Platform.isMacOS
                        ? 'Choose in Finder'
                        : 'Choose folder'),
              ),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: _nameController,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Display name',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(_error!, style: const TextStyle(color: _red)),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _submit,
          child: const Text('Add'),
        ),
      ],
    );
  }
}

class SidebarProject {
  const SidebarProject({
    required this.name,
    required this.path,
    this.active = false,
    this.runtime = false,
  });

  final String name;
  final String path;
  final bool active;
  final bool runtime;
}

class _PluginManagerDialog extends StatefulWidget {
  const _PluginManagerDialog({
    required this.initialPlugins,
    required this.onRefresh,
    required this.onSetEnabled,
  });

  final List<PluginSummaryItem> initialPlugins;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;

  @override
  State<_PluginManagerDialog> createState() => _PluginManagerDialogState();
}

class _PluginManagerDialogState extends State<_PluginManagerDialog> {
  late List<PluginSummaryItem> _plugins;
  String? _busyId;
  String? _error;

  @override
  void initState() {
    super.initState();
    _plugins = widget.initialPlugins;
  }

  Future<void> _refresh() async {
    setState(() {
      _busyId = '__refresh__';
      _error = null;
    });
    try {
      final plugins = await widget.onRefresh();
      if (!mounted) return;
      setState(() {
        _plugins = plugins;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _toggle(PluginSummaryItem plugin, bool enabled) async {
    setState(() {
      _busyId = plugin.id;
      _error = null;
    });
    try {
      final plugins = await widget.onSetEnabled(plugin.id, enabled);
      if (!mounted) return;
      setState(() {
        _plugins = plugins;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: Row(
        children: [
          const Expanded(
            child: Text('Plugins', style: TextStyle(color: _text)),
          ),
          IconButton(
            tooltip: 'Refresh plugins',
            onPressed: _busyId == null ? () => unawaited(_refresh()) : null,
            icon: const Icon(Icons.refresh, color: _muted),
          ),
        ],
      ),
      content: SizedBox(
        width: 620,
        height: 430,
        child: Column(
          children: [
            if (_error != null) ...[
              Container(
                width: double.infinity,
                margin: const EdgeInsets.only(bottom: 10),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: const Color(0x22ff6b8a),
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: const Color(0x55ff6b8a)),
                ),
                child: Text(_error!,
                    style: const TextStyle(color: _red, fontSize: 12)),
              ),
            ],
            Expanded(
              child: _plugins.isEmpty
                  ? const Center(
                      child: Text(
                        'No plugins found for this workspace.',
                        style: TextStyle(color: _muted),
                      ),
                    )
                  : ListView.builder(
                      itemCount: _plugins.length,
                      itemBuilder: (context, index) {
                        final plugin = _plugins[index];
                        final busy = _busyId == plugin.id;
                        return _PluginManagerTile(
                          plugin: plugin,
                          busy: busy,
                          onToggle: (enabled) =>
                              unawaited(_toggle(plugin, enabled)),
                        );
                      },
                    ),
            ),
            const SizedBox(height: 8),
            const Align(
              alignment: Alignment.centerLeft,
              child: Text(
                'Enablement changes are saved to workspace settings. Restart the runtime to reload plugin tools already loaded in this session.',
                style: TextStyle(color: _muted, fontSize: 12),
              ),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Close'),
        ),
      ],
    );
  }
}

class _PluginManagerTile extends StatelessWidget {
  const _PluginManagerTile({
    required this.plugin,
    required this.busy,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final ValueChanged<bool> onToggle;

  @override
  Widget build(BuildContext context) {
    final stateColor = plugin.enabled ? _green : _muted;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0xff171c28),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: plugin.enabled ? const Color(0x4483d982) : _line,
        ),
      ),
      child: Row(
        children: [
          Icon(Icons.extension_outlined, color: stateColor, size: 20),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        plugin.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w900,
                        ),
                      ),
                    ),
                    Text(
                      plugin.version,
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                  ],
                ),
                if (plugin.description.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    plugin.description,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _muted, fontSize: 12),
                  ),
                ],
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _PluginBadge(label: plugin.id, color: _yellow),
                    if (plugin.kind.isNotEmpty)
                      _PluginBadge(label: plugin.kind, color: _blue),
                    _PluginBadge(
                      label: '${plugin.toolCount} tools',
                      color: _muted,
                    ),
                    if (plugin.state.isNotEmpty)
                      _PluginBadge(label: plugin.state, color: stateColor),
                  ],
                ),
                if (plugin.lastError.isNotEmpty) ...[
                  const SizedBox(height: 6),
                  Text(
                    plugin.lastError,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _red, fontSize: 11),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 10),
          busy
              ? const SizedBox(
                  width: 24,
                  height: 24,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : Switch(
                  value: plugin.enabled,
                  activeThumbColor: _green,
                  onChanged: onToggle,
                ),
        ],
      ),
    );
  }
}

class _PluginBadge extends StatelessWidget {
  const _PluginBadge({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: FontWeight.w800,
        ),
      ),
    );
  }
}

class _ProjectHistoryRow extends StatelessWidget {
  const _ProjectHistoryRow({required this.item, required this.onTap});

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: () => onTap(item),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(6, 6, 4, 6),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                  if (item.preview.trim().isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(
                      item.preview,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                  ],
                ],
              ),
            ),
            if (item.running) ...[
              const SizedBox(width: 8),
              Tooltip(
                message:
                    item.status.trim().isEmpty ? 'Running' : item.status.trim(),
                child: const SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: _yellow,
                    backgroundColor: Color(0x223b4352),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ReviewPanel extends StatelessWidget {
  const _ReviewPanel({
    required this.diff,
    required this.todos,
    required this.mode,
    required this.onModeChanged,
    required this.onRefresh,
  });

  final RuntimeDiff? diff;
  final List<TodoListItem> todos;
  final ReviewPanelMode mode;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final lines = diff?.diff.split('\n') ?? const <String>[];
    final totals = _diffTotals(diff);
    final files = parseDiffFileSummaries(diff?.diff ?? '');
    final todoProgress = buildTodoProgress(todos);
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(left: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 10, 8),
            child: Column(
              children: [
                Row(
                  children: [
                    _ReviewModeTab(
                      label: 'Todos',
                      icon: Icons.task_alt,
                      selected: mode == ReviewPanelMode.todos,
                      onTap: () => onModeChanged(ReviewPanelMode.todos),
                    ),
                    const SizedBox(width: 8),
                    _ReviewModeTab(
                      label: 'Summary',
                      icon: Icons.subject,
                      selected: mode == ReviewPanelMode.summary,
                      onTap: () => onModeChanged(ReviewPanelMode.summary),
                    ),
                    const SizedBox(width: 8),
                    _ReviewModeTab(
                      label: 'Review',
                      icon: Icons.fact_check_outlined,
                      selected: mode == ReviewPanelMode.review,
                      onTap: () => onModeChanged(ReviewPanelMode.review),
                    ),
                    const Spacer(),
                    IconButton(
                      tooltip: 'Refresh diff',
                      onPressed: onRefresh,
                      icon: const Icon(Icons.refresh, size: 18, color: _muted),
                    ),
                  ],
                ),
                const SizedBox(height: 16),
                if (mode == ReviewPanelMode.todos)
                  _TodoProgressHeader(progress: todoProgress)
                else
                  Row(
                    children: [
                      const Text(
                        'Last turn',
                        style: TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w800,
                          fontSize: 14,
                        ),
                      ),
                      const Icon(Icons.expand_more, size: 16, color: _muted),
                      const Spacer(),
                      Text(
                        '${totals.files} files',
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${totals.added}',
                        style: const TextStyle(
                            color: _green, fontWeight: FontWeight.w800),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        '-${totals.removed}',
                        style: const TextStyle(
                            color: _red, fontWeight: FontWeight.w800),
                      ),
                    ],
                  ),
              ],
            ),
          ),
          const Divider(height: 1, color: _line),
          Expanded(
            child: mode == ReviewPanelMode.todos
                ? _TodoSidebarView(todos: todos, progress: todoProgress)
                : mode == ReviewPanelMode.summary
                    ? _DiffSummaryView(diff: diff, files: files)
                    : diff == null
                        ? const Center(
                            child: Text('Loading diff...',
                                style: TextStyle(color: _muted)))
                        : lines.where((line) => line.trim().isNotEmpty).isEmpty
                            ? const Center(
                                child: Text('No workspace diff.',
                                    style: TextStyle(color: _muted)))
                            : ListView.builder(
                                padding: const EdgeInsets.symmetric(
                                    horizontal: 10, vertical: 10),
                                itemCount: lines.length,
                                itemBuilder: (context, index) => _DiffLine(
                                    line: lines[index], number: index + 1),
                              ),
          ),
        ],
      ),
    );
  }
}

enum ReviewPanelMode { todos, summary, review }

class _TodoProgressHeader extends StatelessWidget {
  const _TodoProgressHeader({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final percent = (progress.percent * 100).round();
    return Row(
      children: [
        const Text(
          'Todo progress',
          style: TextStyle(
            color: _text,
            fontWeight: FontWeight.w800,
            fontSize: 14,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: FontWeight.w900,
          ),
        ),
        const SizedBox(width: 8),
        Text(
          '$percent%',
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
      ],
    );
  }
}

class _TodoSidebarView extends StatelessWidget {
  const _TodoSidebarView({
    required this.todos,
    required this.progress,
  });

  final List<TodoListItem> todos;
  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    if (todos.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No todos yet. .tastecode-todos.json has no tasks.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        _TodoProgressCard(progress: progress),
        const SizedBox(height: 10),
        for (final todo in todos) _TodoSidebarTile(todo: todo),
      ],
    );
  }
}

class _TodoProgressCard extends StatelessWidget {
  const _TodoProgressCard({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final complete = progress.total > 0 && progress.completed == progress.total;
    final progressColor = complete ? _green : _yellow;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                complete ? Icons.check_circle : Icons.task_alt,
                size: 16,
                color: complete ? _green : _muted,
              ),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Current plan',
                  style: TextStyle(
                    color: _text,
                    fontWeight: FontWeight.w900,
                    fontSize: 12,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: 12,
                  fontWeight: FontWeight.w900,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: LinearProgressIndicator(
              minHeight: 8,
              value: progress.percent,
              backgroundColor: const Color(0x303b4352),
              valueColor: AlwaysStoppedAnimation(progressColor),
            ),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _SummaryPill(
                label: 'done',
                value: '${progress.completed}',
                color: _green,
              ),
              _SummaryPill(
                label: 'active',
                value: '${progress.inProgress}',
                color: _yellow,
              ),
              _SummaryPill(
                label: 'pending',
                value: '${progress.pending}',
                color: _muted,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TodoSidebarTile extends StatelessWidget {
  const _TodoSidebarTile({required this.todo});

  final TodoListItem todo;

  @override
  Widget build(BuildContext context) {
    final statusColor = todoStatusColor(todo.status);
    final contentColor = todo.status == TodoStatus.completed ? _muted : _text;
    final activeForm = todo.activeForm.trim();
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 0, 2, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(todoStatusIcon(todo.status), size: 16, color: statusColor),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  todo.content,
                  style: TextStyle(
                    color: contentColor,
                    fontSize: 12,
                    height: 1.35,
                    fontWeight: todo.status == TodoStatus.inProgress
                        ? FontWeight.w900
                        : FontWeight.w700,
                    decoration: todo.status == TodoStatus.completed
                        ? TextDecoration.lineThrough
                        : TextDecoration.none,
                  ),
                ),
                if (activeForm.isNotEmpty && activeForm != todo.content) ...[
                  const SizedBox(height: 3),
                  Text(
                    activeForm,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      height: 1.25,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ReviewModeTab extends StatelessWidget {
  const _ReviewModeTab({
    required this.label,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(9),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
        decoration: BoxDecoration(
          color: selected ? _softGrey : Colors.transparent,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color: selected ? const Color(0x44f0d35a) : Colors.transparent,
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _yellow : _muted),
            const SizedBox(width: 6),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontWeight: FontWeight.w800,
                fontSize: 13,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DiffSummaryView extends StatelessWidget {
  const _DiffSummaryView({required this.diff, required this.files});

  final RuntimeDiff? diff;
  final List<DiffFileSummary> files;

  @override
  Widget build(BuildContext context) {
    final currentDiff = diff;
    if (currentDiff == null) {
      return const Center(
        child: Text('Loading diff...', style: TextStyle(color: _muted)),
      );
    }
    if (files.isEmpty) {
      return const Center(
        child: Text('No workspace diff.', style: TextStyle(color: _muted)),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        if (currentDiff.truncated || currentDiff.error.trim().isNotEmpty)
          Container(
            margin: const EdgeInsets.only(bottom: 10),
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: const Color(0x22ff6b8a),
              borderRadius: BorderRadius.circular(8),
              border: Border.all(color: const Color(0x55ff6b8a)),
            ),
            child: Text(
              currentDiff.error.trim().isNotEmpty
                  ? currentDiff.error
                  : 'Diff output was truncated.',
              style: const TextStyle(color: _red, fontSize: 12),
            ),
          ),
        for (final file in files) _DiffFileCard(file: file),
      ],
    );
  }
}

class _DiffFileCard extends StatelessWidget {
  const _DiffFileCard({required this.file});

  final DiffFileSummary file;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: const Color(0x15a8b0c0),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Row(
        children: [
          Icon(
            file.added == 0 && file.removed > 0
                ? Icons.remove_circle_outline
                : Icons.description_outlined,
            size: 16,
            color: _muted,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              file.path,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: _text,
                fontSize: 12,
                fontWeight: FontWeight.w800,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: const TextStyle(color: _green, fontWeight: FontWeight.w800),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w800),
          ),
        ],
      ),
    );
  }
}

class _DiffLine extends StatelessWidget {
  const _DiffLine({required this.line, required this.number});

  final String line;
  final int number;

  @override
  Widget build(BuildContext context) {
    final added = line.startsWith('+') && !line.startsWith('+++');
    final removed = line.startsWith('-') && !line.startsWith('---');
    final header = line.startsWith('diff ') ||
        line.startsWith('@@') ||
        line.startsWith('## ');
    final bg = added
        ? const Color(0x2634d399)
        : removed
            ? const Color(0x26ff6b8a)
            : header
                ? const Color(0x1f7dd3fc)
                : Colors.transparent;
    final fg = added
        ? _green
        : removed
            ? const Color(0xffff8fa3)
            : header
                ? _blue
                : _text;
    return Container(
      color: bg,
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 42,
            child: Text(
              '$number',
              textAlign: TextAlign.right,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontFamily: 'monospace',
              ),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: SelectableText(
              line,
              style: TextStyle(
                color: fg,
                fontSize: 12,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffTotals {
  const _DiffTotals({
    required this.files,
    required this.added,
    required this.removed,
  });

  final int files;
  final int added;
  final int removed;
}

class DiffFileSummary {
  const DiffFileSummary({
    required this.path,
    required this.added,
    required this.removed,
  });

  final String path;
  final int added;
  final int removed;
}

List<DiffFileSummary> parseDiffFileSummaries(String rawDiff) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      final marker = RegExp(r' b/(.+)$').firstMatch(line);
      currentPath = marker?.group(1) ?? line.replaceFirst('diff --git ', '');
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files;
}

List<DiffFileSummary> parsePatchFileSummaries(String rawPatch) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawPatch.split('\n')) {
    final fileMatch = RegExp(
      r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    ).firstMatch(line);
    if (fileMatch != null) {
      flush();
      currentPath = fileMatch.group(1)?.trim();
      continue;
    }
    final moveMatch = RegExp(r'^\*\*\* Move to:\s*(.+)$').firstMatch(line);
    if (moveMatch != null) {
      currentPath = moveMatch.group(1)?.trim();
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files.where((file) => file.path.trim().isNotEmpty).toList();
}

_DiffTotals _diffTotals(RuntimeDiff? diff) {
  if (diff == null || diff.diff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(diff.diff);
  final added = files.fold<int>(0, (sum, file) => sum + file.added);
  final removed = files.fold<int>(0, (sum, file) => sum + file.removed);
  return _DiffTotals(files: files.length, added: added, removed: removed);
}

class _TerminalPanel extends StatelessWidget {
  const _TerminalPanel({
    required this.terminals,
    required this.activeTerminalId,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onClear,
    required this.onClose,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final VoidCallback onClear;
  final VoidCallback onClose;

  EmbeddedTerminalSession? get activeTerminal {
    for (final terminal in terminals) {
      if (terminal.id == activeTerminalId) {
        return terminal;
      }
    }
    return terminals.isEmpty ? null : terminals.first;
  }

  @override
  Widget build(BuildContext context) {
    final terminal = activeTerminal;
    final cwd = terminal?.cwd ?? '';
    return Material(
      color: Colors.transparent,
      elevation: 28,
      borderRadius: BorderRadius.circular(8),
      child: Column(
        children: [
          Expanded(
            child: Container(
              decoration: BoxDecoration(
                color: _terminalBackground,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: _line),
                boxShadow: const [
                  BoxShadow(
                    color: Color(0x66000000),
                    blurRadius: 28,
                    offset: Offset(0, 12),
                  ),
                ],
              ),
              child: Column(
                children: [
                  _TerminalTopBar(
                    terminals: terminals,
                    activeTerminalId: terminal?.id,
                    cwd: cwd,
                    onSelectTerminal: onSelectTerminal,
                    onCreateTerminal: onCreateTerminal,
                    onClear: onClear,
                    onClose: onClose,
                  ),
                  const Divider(height: 1, color: _line),
                  Expanded(
                    child: terminal == null
                        ? const Center(
                            child: Text('No terminal active.',
                                style: TextStyle(color: Color(0xffa8b0c0))))
                        : TerminalView(
                            terminal.terminal,
                            controller: terminal.controller,
                            autofocus: true,
                            backgroundOpacity: 1,
                            theme: _tasteCodeTerminalTheme,
                            textStyle: const TerminalStyle(
                              fontSize: 13,
                              height: 1.22,
                              fontFamily: 'Menlo',
                              fontFamilyFallback: [
                                'Monaco',
                                'SF Mono',
                                'Courier New',
                                'monospace',
                              ],
                            ),
                            padding: const EdgeInsets.symmetric(
                              horizontal: 12,
                              vertical: 10,
                            ),
                            onSecondaryTapDown: (details, offset) async {
                              final selection = terminal.controller.selection;
                              if (selection != null) {
                                final text =
                                    terminal.terminal.buffer.getText(selection);
                                terminal.controller.clearSelection();
                                await Clipboard.setData(
                                    ClipboardData(text: text));
                                return;
                              }
                              final data =
                                  await Clipboard.getData('text/plain');
                              final text = data?.text;
                              if (text != null && text.isNotEmpty) {
                                terminal.terminal.paste(text);
                              }
                            },
                          ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _TerminalTopBar extends StatelessWidget {
  const _TerminalTopBar({
    required this.terminals,
    required this.activeTerminalId,
    required this.cwd,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onClear,
    required this.onClose,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final String cwd;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final VoidCallback onClear;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 42,
      color: const Color(0xff151923),
      child: Row(
        children: [
          const SizedBox(width: 10),
          const Icon(Icons.terminal, size: 17, color: _yellow),
          const SizedBox(width: 8),
          Expanded(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (final item in terminals)
                    _TerminalTab(
                      terminal: item,
                      selected: item.id == activeTerminalId,
                      onTap: () => onSelectTerminal(item.id),
                    ),
                ],
              ),
            ),
          ),
          if (cwd.trim().isNotEmpty)
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 260),
              child: Text(
                cwd,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
            ),
          const SizedBox(width: 8),
          _TerminalToolbarButton(
            tooltip: 'New terminal',
            icon: Icons.add,
            onPressed: onCreateTerminal,
          ),
          _TerminalToolbarButton(
            tooltip: 'Clear scrollback',
            icon: Icons.delete_sweep_outlined,
            onPressed: onClear,
          ),
          _TerminalToolbarButton(
            tooltip: 'Close terminal panel',
            icon: Icons.close,
            onPressed: onClose,
          ),
          const SizedBox(width: 6),
        ],
      ),
    );
  }
}

class _TerminalTab extends StatelessWidget {
  const _TerminalTab({
    required this.terminal,
    required this.selected,
    required this.onTap,
  });

  final EmbeddedTerminalSession terminal;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Container(
        height: 34,
        margin: const EdgeInsets.only(right: 4),
        padding: const EdgeInsets.symmetric(horizontal: 10),
        decoration: BoxDecoration(
          color: selected ? _terminalBackground : Colors.transparent,
          borderRadius: const BorderRadius.vertical(top: Radius.circular(7)),
          border: Border(
            top: BorderSide(color: selected ? _line : Colors.transparent),
            left: BorderSide(color: selected ? _line : Colors.transparent),
            right: BorderSide(color: selected ? _line : Colors.transparent),
            bottom: BorderSide(color: selected ? _yellow : Colors.transparent),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.terminal, size: 14, color: selected ? _yellow : _muted),
            const SizedBox(width: 6),
            Text(
              terminal.name,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontSize: 12,
                fontWeight: selected ? FontWeight.w900 : FontWeight.w700,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TerminalToolbarButton extends StatelessWidget {
  const _TerminalToolbarButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      visualDensity: VisualDensity.compact,
      tooltip: tooltip,
      onPressed: onPressed,
      icon: Icon(icon, size: 17, color: _muted),
    );
  }
}

class _DeveloperLogsPanel extends StatelessWidget {
  const _DeveloperLogsPanel({
    required this.logs,
    required this.sources,
    required this.error,
    required this.loading,
    required this.onRefresh,
    required this.onClose,
  });

  final List<RuntimeLogEntry> logs;
  final List<RuntimeLogSource> sources;
  final String error;
  final bool loading;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      elevation: 28,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        decoration: BoxDecoration(
          color: _terminalBackground,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: _line),
          boxShadow: const [
            BoxShadow(
              color: Color(0x66000000),
              blurRadius: 28,
              offset: Offset(0, 12),
            ),
          ],
        ),
        child: Column(
          children: [
            _DeveloperLogsTopBar(
              loading: loading,
              sourceCount: sources.where((source) => source.exists).length,
              logCount: logs.length,
              onCopyAll:
                  logs.isEmpty ? null : () => copyDeveloperLogs(context, logs),
              onRefresh: onRefresh,
              onClose: onClose,
            ),
            const Divider(height: 1, color: _line),
            if (error.trim().isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(14, 8, 14, 0),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    error,
                    style: const TextStyle(color: _red, fontSize: 12),
                  ),
                ),
              ),
            Expanded(
              child: logs.isEmpty
                  ? _DeveloperLogsEmptyState(sources: sources, error: error)
                  : ListView.builder(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 14, vertical: 10),
                      itemCount: logs.length,
                      itemBuilder: (context, index) {
                        return _DeveloperLogLineView(
                          entry: logs[index],
                          onCopy: () =>
                              copyDeveloperLogEntry(context, logs[index]),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DeveloperLogsTopBar extends StatelessWidget {
  const _DeveloperLogsTopBar({
    required this.loading,
    required this.sourceCount,
    required this.logCount,
    required this.onCopyAll,
    required this.onRefresh,
    required this.onClose,
  });

  final bool loading;
  final int sourceCount;
  final int logCount;
  final VoidCallback? onCopyAll;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 42,
      color: const Color(0xff151923),
      child: Row(
        children: [
          const SizedBox(width: 10),
          const Icon(Icons.bug_report_outlined, size: 17, color: _yellow),
          const SizedBox(width: 8),
          const Text(
            'Developer logs',
            style: TextStyle(
              color: _text,
              fontSize: 13,
              fontWeight: FontWeight.w900,
            ),
          ),
          const SizedBox(width: 10),
          Text(
            '$sourceCount sources · $logCount lines',
            style: const TextStyle(color: _muted, fontSize: 11),
          ),
          const Spacer(),
          if (loading)
            const SizedBox(
              width: 13,
              height: 13,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          if (onCopyAll != null)
            _TerminalToolbarButton(
              tooltip: 'Copy visible logs',
              icon: Icons.copy_all_outlined,
              onPressed: onCopyAll!,
            ),
          _TerminalToolbarButton(
            tooltip: 'Refresh logs',
            icon: Icons.refresh,
            onPressed: () => unawaited(onRefresh()),
          ),
          _TerminalToolbarButton(
            tooltip: 'Close developer logs',
            icon: Icons.close,
            onPressed: onClose,
          ),
          const SizedBox(width: 6),
        ],
      ),
    );
  }
}

class _DeveloperLogsEmptyState extends StatelessWidget {
  const _DeveloperLogsEmptyState({
    required this.sources,
    required this.error,
  });

  final List<RuntimeLogSource> sources;
  final String error;

  @override
  Widget build(BuildContext context) {
    final existing = sources.where((source) => source.exists).toList();
    final unavailable = isDeveloperLogsEndpointUnavailable(error);
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        Text(
          unavailable
              ? 'Developer logs are not available in the running TasteCode backend.'
              : existing.isEmpty
                  ? 'No TasteCode log files found yet.'
                  : 'No log lines found in active sources.',
          style: const TextStyle(color: _muted, fontSize: 13),
        ),
        if (unavailable) ...[
          const SizedBox(height: 8),
          const Text(
            'Restart the TasteCode runtime to use the live logs endpoint.',
            style: TextStyle(color: _muted, fontSize: 12),
          ),
        ],
        const SizedBox(height: 10),
        for (final source in sources)
          Padding(
            padding: const EdgeInsets.only(bottom: 5),
            child: SelectableText(
              formatDeveloperLogSource(source),
              style: TextStyle(
                color: source.exists ? _terminalText : _muted,
                fontSize: 11,
                fontFamily: 'monospace',
              ),
            ),
          ),
      ],
    );
  }
}

class _DeveloperLogLineView extends StatelessWidget {
  const _DeveloperLogLineView({
    required this.entry,
    required this.onCopy,
  });

  final RuntimeLogEntry entry;
  final VoidCallback onCopy;

  @override
  Widget build(BuildContext context) {
    final levelColor = logLevelColor(entry.level);
    return Container(
      padding: const EdgeInsets.only(bottom: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      entry.timestamp.isEmpty
                          ? 'no timestamp'
                          : entry.timestamp,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                    Text(
                      entry.level.isEmpty ? entry.kind : entry.level,
                      style: TextStyle(
                        color: levelColor,
                        fontSize: 11,
                        fontFamily: 'monospace',
                        fontWeight: FontWeight.w900,
                      ),
                    ),
                    Text(
                      entry.kind,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                    Text(
                      entry.source,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ],
                ),
                if (entry.message.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  SelectableText(
                    entry.message,
                    style: const TextStyle(
                      color: _terminalText,
                      fontSize: 12,
                      height: 1.35,
                      fontFamily: 'monospace',
                    ),
                  ),
                ],
                if (entry.line.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  SelectableText(
                    entry.line,
                    style: const TextStyle(
                      color: Color(0xffc7ccd8),
                      fontSize: 11,
                      height: 1.35,
                      fontFamily: 'monospace',
                    ),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 6),
          Tooltip(
            message: 'Copy log line',
            child: IconButton(
              visualDensity: VisualDensity.compact,
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              onPressed: onCopy,
              icon: const Icon(Icons.copy, size: 14, color: _muted),
            ),
          ),
        ],
      ),
    );
  }
}

class _ComposerQuickActions extends StatelessWidget {
  const _ComposerQuickActions({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = [
      ('plan', 'Make a short implementation plan for the current task.'),
      ('review', 'Review current changes and list risks before commit.'),
      ('test', 'Run the most relevant tests for the current change.'),
      ('gsd', '/gsd next'),
    ];
    return Align(
      alignment: Alignment.centerLeft,
      child: Wrap(
        spacing: 10,
        runSpacing: 4,
        children: [
          for (final action in actions)
            InkWell(
              borderRadius: BorderRadius.circular(6),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
                child: Text(
                  action.$1,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _ComposerContextProgress extends StatelessWidget {
  const _ComposerContextProgress({required this.contextWindow});

  final RuntimeContext? contextWindow;

  @override
  Widget build(BuildContext context) {
    final used = contextWindow?.used ?? 0;
    final max = contextWindow?.max ?? 0;
    if (max <= 0) {
      return const SizedBox.shrink();
    }
    final pct = contextProgressPercent(used: used, max: max);
    final percent = (pct * 100).round();
    final color = pct >= 0.92
        ? _red
        : pct >= 0.75
            ? _yellow
            : _green;
    final label =
        'ctx ${formatContextTokens(used)}/${formatContextTokens(max)}';
    return Tooltip(
      message:
          'Context window: ${formatContextTokens(used)} used of ${formatContextTokens(max)}',
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox(
            width: 28,
            height: 28,
            child: Stack(
              alignment: Alignment.center,
              children: [
                SizedBox(
                  width: 28,
                  height: 28,
                  child: CircularProgressIndicator(
                    value: pct,
                    strokeWidth: 3,
                    backgroundColor: const Color(0x303b4352),
                    valueColor: AlwaysStoppedAnimation(color),
                  ),
                ),
                Text(
                  '$percent',
                  style: TextStyle(
                    color: color,
                    fontSize: 8,
                    fontWeight: FontWeight.w900,
                    height: 1,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 7),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 86),
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: color,
                fontSize: 11,
                fontWeight: FontWeight.w800,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.permissionMode,
    required this.contextWindow,
    required this.status,
    required this.todos,
    required this.attachments,
    required this.queuedInputs,
    required this.dropActive,
    required this.onInsertQuickPrompt,
    required this.onPickAttachments,
    required this.onFilesDropped,
    required this.onRemoveAttachment,
    required this.onRemoveQueuedInput,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final String status;
  final List<TodoListItem> todos;
  final List<ChatAttachment> attachments;
  final List<QueuedChatInput> queuedInputs;
  final bool dropActive;
  final ValueChanged<String> onInsertQuickPrompt;
  final VoidCallback onPickAttachments;
  final ValueChanged<List<XFile>> onFilesDropped;
  final ValueChanged<ChatAttachment> onRemoveAttachment;
  final ValueChanged<QueuedChatInput> onRemoveQueuedInput;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final composerBorder = dropActive ? _yellow : _line;
    return DropTarget(
      onDragEntered: (_) => onDropActiveChanged(true),
      onDragExited: (_) => onDropActiveChanged(false),
      onDragDone: (details) {
        onDropActiveChanged(false);
        onFilesDropped(details.files);
      },
      child: Container(
        color: _surface,
        padding: const EdgeInsets.fromLTRB(28, 8, 28, 20),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 850),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (queuedInputs.isNotEmpty) ...[
                  _QueuedInputPopup(
                    queuedInputs: queuedInputs,
                    onRemove: onRemoveQueuedInput,
                  ),
                  const SizedBox(height: 8),
                ],
                if (todos.isNotEmpty) ...[
                  _TodoPopup(todos: todos),
                  const SizedBox(height: 8),
                ],
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: _surface,
                    borderRadius: BorderRadius.circular(18),
                    border: Border.all(
                      color: composerBorder,
                      width: dropActive ? 1.6 : 1,
                    ),
                    boxShadow: const [
                      BoxShadow(
                        color: Color(0x66000000),
                        blurRadius: 22,
                        offset: Offset(0, 10),
                      ),
                    ],
                  ),
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(14, 10, 12, 10),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (attachments.isNotEmpty) ...[
                          _AttachmentStrip(
                            attachments: attachments,
                            onRemove: onRemoveAttachment,
                          ),
                          const SizedBox(height: 8),
                        ] else if (dropActive) ...[
                          const _DropHint(),
                          const SizedBox(height: 8),
                        ],
                        Shortcuts(
                          shortcuts: const <ShortcutActivator, Intent>{
                            SingleActivator(LogicalKeyboardKey.enter,
                                meta: true): ActivateIntent(),
                            SingleActivator(LogicalKeyboardKey.enter,
                                control: true): ActivateIntent(),
                          },
                          child: Actions(
                            actions: <Type, Action<Intent>>{
                              ActivateIntent: CallbackAction<Intent>(
                                onInvoke: (_) {
                                  onSubmit();
                                  return null;
                                },
                              ),
                            },
                            child: TextField(
                              controller: controller,
                              focusNode: focusNode,
                              minLines: 1,
                              maxLines: 5,
                              decoration: const InputDecoration(
                                hintText:
                                    'Ask for follow-up changes or drop files',
                                hintStyle: TextStyle(color: _muted),
                                border: InputBorder.none,
                                isDense: true,
                              ),
                              onSubmitted: (_) => onSubmit(),
                            ),
                          ),
                        ),
                        const SizedBox(height: 10),
                        _ComposerQuickActions(
                          onInsertQuickPrompt: onInsertQuickPrompt,
                        ),
                        const SizedBox(height: 8),
                        Row(
                          children: [
                            Tooltip(
                              message: busy
                                  ? 'Attach image or file to the next queued message'
                                  : 'Attach image or file',
                              child: InkWell(
                                borderRadius: BorderRadius.circular(999),
                                onTap: onPickAttachments,
                                child: Container(
                                  width: 32,
                                  height: 32,
                                  decoration: BoxDecoration(
                                    color: attachments.isNotEmpty
                                        ? const Color(0x22f0d35a)
                                        : const Color(0x10ffffff),
                                    shape: BoxShape.circle,
                                    border: Border.all(
                                      color: attachments.isNotEmpty
                                          ? const Color(0x77f0d35a)
                                          : const Color(0x223b4352),
                                    ),
                                  ),
                                  child: const Icon(
                                    Icons.attach_file,
                                    color: _muted,
                                    size: 18,
                                  ),
                                ),
                              ),
                            ),
                            const SizedBox(width: 12),
                            _PermissionModeMenu(
                              value: permissionMode,
                              onSelected: onSelectPermissionMode,
                            ),
                            const Spacer(),
                            if (attachments.isNotEmpty) ...[
                              Text(
                                '${attachments.length} files',
                                style: const TextStyle(
                                  color: _muted,
                                  fontSize: 12,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                              const SizedBox(width: 10),
                            ],
                            if ((contextWindow?.max ?? 0) > 0) ...[
                              _ComposerContextProgress(
                                contextWindow: contextWindow,
                              ),
                              const SizedBox(width: 10),
                            ],
                            ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 112),
                              child: Text(
                                session?.model ?? status,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                    color: _muted, fontSize: 12),
                              ),
                            ),
                            const SizedBox(width: 4),
                            const Icon(Icons.expand_more,
                                color: _muted, size: 16),
                            const SizedBox(width: 12),
                            if (busy) ...[
                              Tooltip(
                                message: 'Stop current turn',
                                child: InkWell(
                                  onTap: onStopTurn,
                                  borderRadius: BorderRadius.circular(999),
                                  child: Container(
                                    width: 34,
                                    height: 34,
                                    decoration: BoxDecoration(
                                      color: const Color(0x22ff6b8a),
                                      shape: BoxShape.circle,
                                      border: Border.all(
                                        color: const Color(0x66ff6b8a),
                                      ),
                                    ),
                                    child: const Icon(
                                      Icons.stop_rounded,
                                      size: 18,
                                      color: _red,
                                    ),
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                            ],
                            Tooltip(
                              message: busy ? 'Queue message' : 'Send',
                              child: InkWell(
                                onTap: onSubmit,
                                borderRadius: BorderRadius.circular(999),
                                child: Container(
                                  width: 34,
                                  height: 34,
                                  decoration: BoxDecoration(
                                    color: busy
                                        ? const Color(0xff7dd3fc)
                                        : _yellow,
                                    shape: BoxShape.circle,
                                  ),
                                  child: Icon(
                                    busy
                                        ? Icons.playlist_add
                                        : Icons.arrow_upward,
                                    size: 18,
                                    color: const Color(0xff171c28),
                                  ),
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PermissionModeMenu extends StatelessWidget {
  const _PermissionModeMenu({
    required this.value,
    required this.onSelected,
  });

  final String value;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizePermissionMode(value);
    final color = permissionModeColor(normalized);
    return PopupMenuButton<String>(
      tooltip: 'Permission mode',
      color: _surface,
      onSelected: onSelected,
      itemBuilder: (context) => permissionModeOptions.map((mode) {
        final selected = normalized == mode;
        final optionColor = permissionModeColor(mode);
        return PopupMenuItem<String>(
          value: mode,
          child: Row(
            children: [
              Icon(permissionModeIcon(mode), color: optionColor, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      permissionModeLabel(mode),
                      style: const TextStyle(
                        color: _text,
                        fontSize: 13,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    Text(
                      permissionModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: optionColor, size: 16),
            ],
          ),
        );
      }).toList(),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(permissionModeIcon(normalized), color: color, size: 16),
          const SizedBox(width: 5),
          Text(
            permissionModeLabel(normalized),
            style: TextStyle(
              color: color,
              fontWeight: FontWeight.w800,
              fontSize: 12,
            ),
          ),
          Icon(Icons.expand_more, color: color, size: 16),
        ],
      ),
    );
  }
}

class _AttachmentStrip extends StatelessWidget {
  const _AttachmentStrip({
    required this.attachments,
    required this.onRemove,
  });

  final List<ChatAttachment> attachments;
  final ValueChanged<ChatAttachment> onRemove;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final attachment in attachments)
              _AttachmentChip(
                attachment: attachment,
                onRemove: () => onRemove(attachment),
              ),
          ],
        ),
      ),
    );
  }
}

class _AttachmentChip extends StatelessWidget {
  const _AttachmentChip({
    required this.attachment,
    required this.onRemove,
  });

  final ChatAttachment attachment;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final color = attachment.isImage ? _blue : _yellow;
    return Container(
      width: 190,
      margin: const EdgeInsets.only(right: 8),
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.11),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Row(
        children: [
          Icon(
            attachment.isImage ? Icons.image_outlined : Icons.attach_file,
            color: color,
            size: 17,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  attachment.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: color,
                    fontSize: 12,
                    fontWeight: FontWeight.w900,
                  ),
                ),
                Text(
                  attachment.kind,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 10),
                ),
              ],
            ),
          ),
          IconButton(
            visualDensity: VisualDensity.compact,
            tooltip: 'Remove attachment',
            onPressed: onRemove,
            icon: const Icon(Icons.close, color: _muted, size: 15),
          ),
        ],
      ),
    );
  }
}

class _DropHint extends StatelessWidget {
  const _DropHint();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: const Color(0x16f0d35a),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x55f0d35a)),
      ),
      child: const Row(
        children: [
          Icon(Icons.upload_file, color: _yellow, size: 17),
          SizedBox(width: 8),
          Expanded(
            child: Text(
              'Drop images or files here',
              style: TextStyle(
                color: _yellow,
                fontSize: 12,
                fontWeight: FontWeight.w900,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _QueuedInputPopup extends StatelessWidget {
  const _QueuedInputPopup({
    required this.queuedInputs,
    required this.onRemove,
  });

  final List<QueuedChatInput> queuedInputs;
  final ValueChanged<QueuedChatInput> onRemove;

  @override
  Widget build(BuildContext context) {
    final visible = queuedInputs.take(5).toList();
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 210),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.playlist_add, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Queued messages',
                    style: TextStyle(
                      color: _text,
                      fontWeight: FontWeight.w900,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${queuedInputs.length}',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Flexible(
              child: ListView.builder(
                shrinkWrap: true,
                itemCount: visible.length,
                itemBuilder: (context, index) {
                  final item = visible[index];
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        SizedBox(
                          width: 19,
                          height: 19,
                          child: Center(
                            child: Text(
                              '${index + 1}',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: FontWeight.w900,
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            item.preview,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _text,
                              fontSize: 12,
                              height: 1.25,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        if (item.attachments.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(top: 2, right: 4),
                            child: Text(
                              '${item.attachments.length} files',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: FontWeight.w800,
                              ),
                            ),
                          ),
                        InkWell(
                          borderRadius: BorderRadius.circular(999),
                          onTap: () => onRemove(item),
                          child: const Padding(
                            padding: EdgeInsets.all(3),
                            child: Icon(Icons.close, color: _muted, size: 15),
                          ),
                        ),
                      ],
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TodoPopup extends StatelessWidget {
  const _TodoPopup({required this.todos});

  final List<TodoListItem> todos;

  @override
  Widget build(BuildContext context) {
    final visible = todos.take(6).toList();
    final progress = buildTodoProgress(todos);
    final percent = (progress.percent * 100).round();
    final progressColor =
        progress.completed >= progress.total ? _green : _yellow;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 220),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.task_alt, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Todos',
                    style: TextStyle(
                      color: _text,
                      fontWeight: FontWeight.w900,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${progress.completed}/${progress.total} $percent%',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            ClipRRect(
              borderRadius: BorderRadius.circular(999),
              child: LinearProgressIndicator(
                minHeight: 5,
                value: progress.percent,
                backgroundColor: const Color(0x303b4352),
                valueColor: AlwaysStoppedAnimation(progressColor),
              ),
            ),
            const SizedBox(height: 8),
            Flexible(
              child: ListView.builder(
                shrinkWrap: true,
                itemCount: visible.length,
                itemBuilder: (context, index) {
                  final todo = visible[index];
                  final done = todo.status == TodoStatus.completed;
                  final active = todo.status == TodoStatus.inProgress;
                  final color = done
                      ? _green
                      : active
                          ? _yellow
                          : _muted;
                  final textColor = done ? _muted : _text;
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Icon(
                          done
                              ? Icons.check_circle
                              : active
                                  ? Icons.radio_button_checked
                                  : Icons.radio_button_unchecked,
                          size: 15,
                          color: color,
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            todo.content,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: textColor,
                              fontSize: 12,
                              fontWeight:
                                  active ? FontWeight.w900 : FontWeight.w700,
                              decoration: done
                                  ? TextDecoration.lineThrough
                                  : TextDecoration.none,
                            ),
                          ),
                        ),
                      ],
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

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

class TurnToolSummary {
  const TurnToolSummary({
    required this.changedFiles,
  });

  final List<DiffFileSummary> changedFiles;

  bool get hasChanges => changedFiles.isNotEmpty;

  int get added => changedFiles.fold<int>(0, (sum, file) => sum + file.added);

  int get removed =>
      changedFiles.fold<int>(0, (sum, file) => sum + file.removed);
}

TurnToolSummary buildTurnToolSummary(List<RuntimeTool> tools) {
  final files = <String, DiffFileSummary>{};
  for (final tool in tools) {
    for (final file in extractChangedFileSummaries(tool)) {
      final path = file.path.trim();
      if (path.isEmpty) {
        continue;
      }
      final existing = files[path];
      files[path] = existing == null
          ? file
          : DiffFileSummary(
              path: existing.path,
              added: existing.added + file.added,
              removed: existing.removed + file.removed,
            );
    }
  }
  return TurnToolSummary(changedFiles: files.values.take(12).toList());
}

class ToolLineSummary {
  const ToolLineSummary({
    required this.title,
    required this.meta,
    required this.filePath,
    required this.added,
    required this.removed,
    required this.color,
  });

  final String title;
  final String meta;
  final String filePath;
  final int added;
  final int removed;
  final Color color;
}

class ToolFriendlyDetail {
  const ToolFriendlyDetail({
    required this.label,
    required this.value,
    this.isError = false,
  });

  final String label;
  final String value;
  final bool isError;
}

class ToolDisplayGroup {
  const ToolDisplayGroup({
    required this.tools,
    required this.kind,
  });

  final List<RuntimeTool> tools;
  final ToolDisplayGroupKind kind;

  bool get exploring => kind == ToolDisplayGroupKind.exploring;
  bool get activity => kind == ToolDisplayGroupKind.activity;
  bool get independent => kind == ToolDisplayGroupKind.independent;
}

enum ToolDisplayGroupKind { exploring, activity, independent }

List<ToolDisplayGroup> groupToolDisplayItems(List<RuntimeTool> tools) {
  final groups = <ToolDisplayGroup>[];
  var pending = <RuntimeTool>[];
  ToolDisplayGroupKind? pendingKind;

  void flushPending() {
    if (pending.isEmpty || pendingKind == null) {
      return;
    }
    groups.add(ToolDisplayGroup(
      tools: List<RuntimeTool>.unmodifiable(pending),
      kind: pendingKind!,
    ));
    pending = <RuntimeTool>[];
    pendingKind = null;
  }

  void addPending(RuntimeTool tool, ToolDisplayGroupKind kind) {
    if (pendingKind != kind) {
      flushPending();
      pendingKind = kind;
    }
    pending.add(tool);
  }

  for (final tool in tools) {
    if (isIndependentTool(tool)) {
      flushPending();
      groups.add(ToolDisplayGroup(
        tools: [tool],
        kind: ToolDisplayGroupKind.independent,
      ));
      continue;
    }
    if (isExplorationTool(tool.name)) {
      addPending(tool, ToolDisplayGroupKind.exploring);
      continue;
    }
    addPending(tool, ToolDisplayGroupKind.activity);
  }
  flushPending();
  return groups;
}

bool isExplorationTool(String name) {
  final simple = simplifyToolName(name);
  return simple == 'read' || simple == 'search';
}

bool isIndependentTool(RuntimeTool tool) {
  return isFileChangeTool(tool) || isExecutionTool(tool);
}

bool isExecutionTool(RuntimeTool tool) {
  return simplifyToolName(tool.name) == 'terminal';
}

bool isFileChangeTool(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  if (simple == 'edit' || simple == 'write' || simple == 'create') {
    return true;
  }
  if (_hasPatchChangeInput(tool.input)) {
    return true;
  }
  if (extractToolPatchPreviewLines(tool).isNotEmpty) {
    return true;
  }
  final totals = _toolChangeTotals(tool);
  return totals.added > 0 || totals.removed > 0;
}

String activityToolLabel(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final title = summary.title.trim();
  final meta = summary.meta.trim();
  if (meta.isNotEmpty && title == simplifyToolName(tool.name)) {
    return '$title $meta';
  }
  if (title.isNotEmpty && title != 'tool') {
    return title;
  }
  if (meta.isNotEmpty) {
    return meta;
  }
  return summarizeToolInput(tool.input);
}

String explorationToolLabel(RuntimeTool tool) => activityToolLabel(tool);

ToolLineSummary buildToolLineSummary(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final patchLines = extractToolPatchPreviewLines(tool);
  final totals = _toolChangeTotals(tool);
  var filePath = _toolFilePath(inputMap, outputMap);
  if (filePath.isEmpty) {
    filePath = _patchToolFilePath(tool.input);
  }
  if (filePath.isEmpty) {
    filePath = _patchToolFilePath(tool.output);
  }
  final patchVerb = _patchToolVerb(tool.input);
  final hasPatchInput =
      patchVerb.isNotEmpty || _hasPatchChangeInput(tool.input);
  final isFileOperation = simple == 'read' ||
      simple == 'edit' ||
      simple == 'write' ||
      simple == 'create';
  final hasFileChange = simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      patchLines.isNotEmpty ||
      hasPatchInput;
  final hasFileTarget =
      isFileOperation && filePath.isNotEmpty && _looksLikePath(filePath);
  final command = _toolCommand(tool.input);
  final statusMeta = toolStatusMeta(tool);
  final title = simple == 'terminal' && command.isNotEmpty
      ? 'run ${previewText(command, max: 64)}'
      : hasFileChange
          ? '${patchVerb.isNotEmpty ? patchVerb : _fileToolVerb(simple, outputMap)} ${_basename(filePath.isEmpty ? summarizeToolInput(tool.input) : filePath)}'
          : hasFileTarget
              ? '${_fileToolVerb(simple, outputMap)} ${_basename(filePath)}'
              : toolTitle(tool);
  final inputMeta = hasFileChange || hasFileTarget || simple == 'terminal'
      ? ''
      : previewText(summarizeToolInput(tool.input), max: 90);
  final meta = [
    if (statusMeta.isNotEmpty) statusMeta,
    if (inputMeta.isNotEmpty) inputMeta,
  ].join(' · ');
  final color = tool.isError
      ? _red
      : tool.running
          ? _blue
          : hasFileChange
              ? _yellow
              : _muted;
  return ToolLineSummary(
    title: title.trim().isEmpty ? 'tool' : title,
    meta: meta,
    filePath: filePath,
    added: totals.added,
    removed: totals.removed,
    color: color,
  );
}

List<DiffFileSummary> extractChangedFileSummaries(RuntimeTool tool) {
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);

  final recordFiles = _changedFileRecordSummaries(outputMap);
  if (recordFiles.isNotEmpty) {
    return recordFiles;
  }

  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && gitDiff.trim().isNotEmpty) {
    final files = parseDiffFileSummaries(gitDiff);
    if (files.isNotEmpty) {
      return files;
    }
  }

  final outputDiffFiles = parseDiffFileSummaries(tool.output);
  if (outputDiffFiles.isNotEmpty) {
    return outputDiffFiles;
  }

  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  final patchTotals = _countPatchLines(patch);
  if (patchTotals.added > 0 || patchTotals.removed > 0) {
    final filePath = _toolFilePath(inputMap, outputMap);
    if (filePath.isNotEmpty) {
      return [
        DiffFileSummary(
          path: filePath,
          added: patchTotals.added,
          removed: patchTotals.removed,
        ),
      ];
    }
  }

  final patchFiles = [
    ...parsePatchFileSummaries(tool.input),
    ...parsePatchFileSummaries(tool.output),
  ];
  if (patchFiles.isNotEmpty) {
    return patchFiles;
  }

  final simple = simplifyToolName(tool.name);
  if (simple == 'edit' || simple == 'write' || simple == 'create') {
    final summary = buildToolLineSummary(tool);
    if (summary.filePath.isNotEmpty) {
      return [
        DiffFileSummary(
          path: summary.filePath,
          added: summary.added,
          removed: summary.removed,
        ),
      ];
    }
  }

  return const [];
}

List<DiffFileSummary> _changedFileRecordSummaries(
  Map<String, dynamic> outputMap,
) {
  final files = <DiffFileSummary>[];

  void collect(Iterable<Object?> records, {required bool allowZeroChange}) {
    for (final item in records) {
      final record = _jsonMap(item);
      if (record.isEmpty) {
        continue;
      }
      final path = _changedFileRecordPath(record);
      if (path.isEmpty) {
        continue;
      }
      final added = _int(record['addedLines'],
          fallback: _int(record['added_lines'],
              fallback:
                  _int(record['additions'], fallback: _int(record['added']))));
      final removed = _int(record['removedLines'],
          fallback: _int(record['removed_lines'],
              fallback: _int(record['deletions'],
                  fallback: _int(record['removed']))));
      if (!allowZeroChange && added == 0 && removed == 0) {
        continue;
      }
      files.add(DiffFileSummary(path: path, added: added, removed: removed));
    }
  }

  collect(_list(outputMap['changedFiles']), allowZeroChange: true);
  collect(_list(outputMap['changed_files']), allowZeroChange: true);
  collect(_list(outputMap['files']), allowZeroChange: false);
  return files;
}

String _changedFileRecordPath(Map<String, dynamic> record) {
  for (final key in const [
    'path',
    'filePath',
    'file_path',
    'file',
    'name',
  ]) {
    final value = _string(record[key]).trim();
    if (value.isNotEmpty && _looksLikePath(value)) {
      return value;
    }
  }
  return '';
}

_DiffTotals _toolChangeTotals(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  final patchTotals = _countPatchLines(patch);
  if (patchTotals.added > 0 || patchTotals.removed > 0) {
    return patchTotals;
  }
  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && gitDiff.trim().isNotEmpty) {
    return _diffTotals(RuntimeDiff(
      diff: gitDiff,
      hasChanges: true,
      truncated: false,
      error: '',
    ));
  }
  final changedFileTotals = _countChangedFileRecords(outputMap);
  if (changedFileTotals.added > 0 || changedFileTotals.removed > 0) {
    return changedFileTotals;
  }
  final inputMap = _decodeToolMap(tool.input);
  final simple = simplifyToolName(tool.name);
  if (simple == 'edit') {
    return _DiffTotals(
      files: 1,
      added: _lineCount(_string(inputMap['new_string'])),
      removed: _lineCount(_string(inputMap['old_string'])),
    );
  }
  if (simple == 'write' || simple == 'create') {
    final contentLines = _lineCount(_string(inputMap['content']));
    final original = _findNestedToolValue(outputMap, 'originalFile');
    return _DiffTotals(
      files: 1,
      added: contentLines,
      removed: original is String ? _lineCount(original) : 0,
    );
  }
  return const _DiffTotals(files: 0, added: 0, removed: 0);
}

_DiffTotals _countChangedFileRecords(Map<String, dynamic> outputMap) {
  final records = [
    ..._list(outputMap['changedFiles']),
    ..._list(outputMap['changed_files']),
    ..._list(outputMap['files']),
  ];
  var files = 0;
  var added = 0;
  var removed = 0;
  for (final item in records) {
    final record = _jsonMap(item);
    if (record.isEmpty) {
      continue;
    }
    files++;
    added += _int(record['addedLines'],
        fallback: _int(record['added_lines'],
            fallback:
                _int(record['additions'], fallback: _int(record['added']))));
    removed += _int(record['removedLines'],
        fallback: _int(record['removed_lines'],
            fallback:
                _int(record['deletions'], fallback: _int(record['removed']))));
  }
  return _DiffTotals(files: files, added: added, removed: removed);
}

List<String> extractToolPatchPreviewLines(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  if (patch is! List) {
    return const [];
  }
  final lines = <String>[];
  for (final hunk in patch) {
    if (hunk is! Map) {
      continue;
    }
    for (final line in _list(hunk['lines'])) {
      final text = line.toString();
      if (text.startsWith('+') || text.startsWith('-')) {
        lines.add(text);
      }
    }
  }
  return lines;
}

_DiffTotals _countPatchLines(Object? patch) {
  if (patch is! List) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  var added = 0;
  var removed = 0;
  for (final hunk in patch) {
    if (hunk is! Map) {
      continue;
    }
    for (final rawLine in _list(hunk['lines'])) {
      final line = rawLine.toString();
      if (line.startsWith('+') && !line.startsWith('+++')) {
        added++;
      } else if (line.startsWith('-') && !line.startsWith('---')) {
        removed++;
      }
    }
  }
  return _DiffTotals(
    files: added > 0 || removed > 0 ? 1 : 0,
    added: added,
    removed: removed,
  );
}

Map<String, dynamic> _decodeToolMap(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return <String, dynamic>{};
  }
  try {
    return _jsonMap(jsonDecode(trimmed));
  } catch (_) {
    return <String, dynamic>{};
  }
}

Object? _findNestedToolValue(Object? value, String key) {
  if (value is Map) {
    for (final entry in value.entries) {
      if (entry.key.toString() == key) {
        return entry.value;
      }
      final found = _findNestedToolValue(entry.value, key);
      if (found != null) {
        return found;
      }
    }
  } else if (value is List) {
    for (final item in value) {
      final found = _findNestedToolValue(item, key);
      if (found != null) {
        return found;
      }
    }
  }
  return null;
}

String _toolFilePath(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  for (final value in [
    outputMap['filePath'],
    outputMap['path'],
    outputMap['file_path'],
    outputMap['absolute_path'],
    _findNestedToolValue(outputMap, 'filePath'),
    _findNestedToolValue(outputMap, 'file_path'),
    _findNestedToolValue(outputMap, 'path'),
    _findNestedToolValue(outputMap, 'absolute_path'),
    _findNestedToolValue(outputMap, 'targetPath'),
    _findNestedToolValue(outputMap, 'target_path'),
    inputMap['path'],
    inputMap['filePath'],
    inputMap['file_path'],
    inputMap['absolute_path'],
    inputMap['targetPath'],
    inputMap['target_path'],
    inputMap['file'],
    _findNestedToolValue(inputMap, 'filePath'),
    _findNestedToolValue(inputMap, 'file_path'),
    _findNestedToolValue(inputMap, 'path'),
    _findNestedToolValue(inputMap, 'absolute_path'),
    _findNestedToolValue(inputMap, 'targetPath'),
    _findNestedToolValue(inputMap, 'target_path'),
  ]) {
    final text = _string(value).trim();
    if (text.isNotEmpty) {
      return text;
    }
  }
  return '';
}

String _fileToolVerb(String simple, Map<String, dynamic> outputMap) {
  final type = _string(outputMap['type']).toLowerCase();
  if (type == 'create') {
    return 'created';
  }
  return switch (simple) {
    'edit' => 'edited',
    'write' => 'wrote',
    'create' => 'created',
    'read' => 'read',
    _ => 'changed',
  };
}

int _lineCount(String value) {
  if (value.isEmpty) {
    return 0;
  }
  final lines = value.split('\n');
  if (lines.isNotEmpty && lines.last.isEmpty && value.endsWith('\n')) {
    return lines.length - 1;
  }
  return lines.length;
}

List<ToolFriendlyDetail> buildToolFriendlyDetails(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  final summary = buildToolLineSummary(tool);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final details = <ToolFriendlyDetail>[];
  final seen = <String>{};

  void add(String label, String value, {bool isError = false}) {
    final normalized = value.trim();
    if (normalized.isEmpty) {
      return;
    }
    final key = '${label.toLowerCase()}::$normalized';
    if (!seen.add(key)) {
      return;
    }
    details.add(ToolFriendlyDetail(
      label: label,
      value: normalized,
      isError: isError,
    ));
  }

  final target = summary.filePath.isNotEmpty
      ? summary.filePath
      : _firstKnownToolString(inputMap, const [
          'path',
          'filePath',
          'file_path',
          'absolute_path',
          'targetPath',
          'target_path',
          'url',
        ]);
  if (target.isNotEmpty) {
    add(_looksLikePath(target) ? 'file' : 'target', target);
  }

  final command = _toolCommand(tool.input);
  if (command.isNotEmpty) {
    add('command', command);
  }

  if (simple == 'search') {
    final query = _firstKnownToolString(inputMap, const [
      'query',
      'pattern',
      'search',
      'needle',
    ]);
    add('search', query);
    add('result', toolOutputPreview(tool));
  } else if (simple == 'read') {
    add('range', _toolReadLineRange(inputMap, outputMap));
    add('result', toolOutputPreview(tool));
  } else if (simple == 'terminal') {
    final cwd = _firstKnownToolString(inputMap, const ['cwd', 'workingDir']);
    add('folder', cwd);
    add('result', toolOutputPreview(tool), isError: tool.isError);
    add('stdout', _firstKnownToolString(outputMap, const ['stdout']));
    add('stderr', _firstKnownToolString(outputMap, const ['stderr']),
        isError: true);
  } else if (isFileChangeTool(tool)) {
    final totals = _toolChangeTotals(tool);
    if (totals.added > 0 || totals.removed > 0) {
      add('changes', '+${totals.added} -${totals.removed}');
    }
    add('result', toolOutputPreview(tool), isError: tool.isError);
  } else if (simple == 'todo') {
    final todos = _friendlyTodoDetail(inputMap, outputMap);
    if (todos.isNotEmpty) {
      add('todos', todos);
    }
    add('result', toolOutputPreview(tool), isError: tool.isError);
  } else {
    _addFriendlyKnownFields(add, inputMap);
    add('result', toolOutputPreview(tool), isError: tool.isError);
    if (details.length < 4) {
      _addFriendlyGenericFields(add, inputMap);
    }
  }

  if (tool.isError && details.every((detail) => !detail.isError)) {
    final error = _firstKnownToolString(outputMap, const [
      'error',
      'message',
      'detail',
      'stderr',
    ]);
    add('error', error, isError: true);
  }
  if (details.isEmpty) {
    add('summary', summary.title);
  }
  return details;
}

void _addFriendlyKnownFields(
  void Function(String label, String value, {bool isError}) add,
  Map<String, dynamic> inputMap,
) {
  for (final item in const [
    ('action', ['action', 'mode']),
    ('prompt', ['prompt', 'input', 'text']),
    ('objective', ['objective', 'goal']),
    ('url', ['url']),
    ('query', ['query', 'pattern']),
    ('target', ['target', 'name']),
  ]) {
    add(item.$1, _firstKnownToolString(inputMap, item.$2));
  }
}

void _addFriendlyGenericFields(
  void Function(String label, String value, {bool isError}) add,
  Map<String, dynamic> inputMap,
) {
  var count = 0;
  for (final entry in inputMap.entries) {
    if (count >= 4 || _isInternalToolField(entry.key)) {
      continue;
    }
    final value = _friendlyToolValue(entry.value);
    if (value.isEmpty) {
      continue;
    }
    add(_humanizeToolKey(entry.key), value);
    count++;
  }
}

bool _isInternalToolField(String key) {
  final normalized = key.replaceAll('_', '').replaceAll('-', '').toLowerCase();
  return const {
    'id',
    'tooluseid',
    'toolcallid',
    'callid',
    'allowedmounts',
    'sandboxpermissions',
    'sandbox',
    'timeoutms',
    'timeout',
    'metadata',
    'raw',
  }.contains(normalized);
}

String _friendlyTodoDetail(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  final todos = [
    ..._list(outputMap['newTodos']),
    ..._list(outputMap['new_todos']),
    ..._list(outputMap['todos']),
    ..._list(inputMap['todos']),
  ];
  if (todos.isEmpty) {
    return '';
  }
  return todos.take(8).map((item) {
    final map = _jsonMap(item);
    if (map.isEmpty) {
      return '- ${item.toString()}';
    }
    final content = _string(map['content'],
        fallback: _string(map['task'],
            fallback: _string(map['title'], fallback: _string(map['text']))));
    final status = _string(map['status'], fallback: _string(map['state']));
    return status.trim().isEmpty ? '- $content' : '- [$status] $content';
  }).join('\n');
}

String _toolReadLineRange(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  final file = _jsonMap(outputMap['file']);
  final source = file.isNotEmpty ? file : outputMap;
  final start = _int(source['startLine'],
      fallback: _int(source['start_line'],
          fallback: _int(inputMap['startLine'],
              fallback: _int(inputMap['start_line']))));
  final count = _int(source['numLines'],
      fallback: _int(source['num_lines'],
          fallback:
              _int(inputMap['limit'], fallback: _int(inputMap['lines']))));
  if (count <= 0) {
    return '';
  }
  final first = start <= 0 ? 1 : start;
  return 'lines $first-${first + count - 1}';
}

String _toolCommand(String rawInput) {
  final trimmed = rawInput.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final inputMap = _decodeToolMap(trimmed);
  if (inputMap.isEmpty) {
    return trimmed.startsWith('{') || trimmed.startsWith('[') ? '' : trimmed;
  }
  final direct = _firstKnownToolString(inputMap, const [
    'command',
    'cmd',
    'script',
    'shellCommand',
    'shell_command',
  ]);
  if (direct.isNotEmpty) {
    return direct;
  }
  final arguments =
      inputMap['arguments'] ?? inputMap['args'] ?? inputMap['argv'];
  final fromArguments = _commandFromToolValue(arguments);
  if (fromArguments.isNotEmpty) {
    return fromArguments;
  }
  return '';
}

String _commandFromToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    final parsed = _decodeToolMap(trimmed);
    if (parsed.isNotEmpty) {
      return _firstKnownToolString(parsed, const [
        'command',
        'cmd',
        'script',
        'shellCommand',
        'shell_command',
      ]);
    }
    return trimmed;
  }
  if (value is List) {
    return value.map((item) => item.toString()).where((item) {
      return item.trim().isNotEmpty;
    }).join(' ');
  }
  if (value is Map) {
    return _firstKnownToolString(_jsonMap(value), const [
      'command',
      'cmd',
      'script',
      'shellCommand',
      'shell_command',
    ]);
  }
  return '';
}

String toolStatusMeta(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final status = _toolStatusLabel(tool, outputMap);
  final duration = _toolDurationLabel(outputMap);
  return [
    if (status.isNotEmpty) status,
    if (duration.isNotEmpty) duration,
  ].join(' · ');
}

String _toolStatusLabel(RuntimeTool tool, Map<String, dynamic> outputMap) {
  if (tool.running) {
    return 'running';
  }
  if (tool.isError) {
    return 'error';
  }
  if (_bool(outputMap['interrupted'])) {
    final reason = _string(outputMap['returnCodeInterpretation'],
            fallback: _string(outputMap['return_code_interpretation']))
        .trim();
    return reason.isEmpty ? 'interrupted' : reason;
  }
  final exitCode = _optionalInt(outputMap['exitCode']) ??
      _optionalInt(outputMap['exit_code']) ??
      _optionalInt(outputMap['returnCode']) ??
      _optionalInt(outputMap['return_code']);
  if (exitCode != null) {
    return exitCode == 0 ? 'success' : 'exit $exitCode';
  }
  final status = _string(outputMap['status']).trim().toLowerCase();
  if (status.isNotEmpty) {
    if (status == 'ok' || status == 'done' || status == 'completed') {
      return 'success';
    }
    return status;
  }
  if (tool.output.trim().isNotEmpty) {
    return 'success';
  }
  return '';
}

String _toolDurationLabel(Map<String, dynamic> outputMap) {
  final durationMs = _optionalInt(outputMap['durationMs']) ??
      _optionalInt(outputMap['duration_ms']) ??
      _optionalInt(outputMap['elapsedMs']) ??
      _optionalInt(outputMap['elapsed_ms']);
  if (durationMs == null || durationMs <= 0) {
    return '';
  }
  if (durationMs < 1000) {
    return '${durationMs}ms';
  }
  final seconds = durationMs / 1000;
  return seconds >= 10
      ? '${seconds.toStringAsFixed(0)}s'
      : '${seconds.toStringAsFixed(1)}s';
}

int? _optionalInt(Object? value) {
  if (value == null) {
    return null;
  }
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value.toString());
}

String _firstKnownToolString(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    final value = _string(map[key]).trim();
    if (value.isNotEmpty) {
      return value;
    }
  }
  for (final key in keys) {
    final value = _findNestedToolValue(map, key);
    final text = _string(value).trim();
    if (text.isNotEmpty) {
      return text;
    }
  }
  return '';
}

String _friendlyToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed;
  }
  if (value is num || value is bool) {
    return value.toString();
  }
  if (value is List) {
    if (value.isEmpty) {
      return '';
    }
    return value.take(6).map(_friendlyToolValue).where((item) {
      return item.trim().isNotEmpty;
    }).join('\n');
  }
  if (value is Map) {
    final map = _jsonMap(value);
    for (final key in const ['message', 'summary', 'status', 'path', 'name']) {
      final text = _string(map[key]).trim();
      if (text.isNotEmpty) {
        return text;
      }
    }
    return '${map.length} fields';
  }
  return value.toString();
}

String toolFullData(RuntimeTool tool) {
  return formatToolFriendlyDetails(tool);
}

Future<void> copyToolFullData(BuildContext context, RuntimeTool tool) async {
  await Clipboard.setData(ClipboardData(text: toolFullData(tool)));
  if (!context.mounted) {
    return;
  }
  ScaffoldMessenger.of(context).showSnackBar(
    const SnackBar(content: Text('Tool details copied')),
  );
}

String formatToolFriendlyDetails(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final lines = <String>[
    summary.title,
    if (tool.running) 'status: running',
    if (tool.isError) 'status: failed',
  ];
  for (final detail in buildToolFriendlyDetails(tool)) {
    lines.add('${detail.label}: ${detail.value}');
  }
  return lines.join('\n');
}

Future<void> copyDeveloperLogEntry(
  BuildContext context,
  RuntimeLogEntry entry,
) async {
  await Clipboard.setData(ClipboardData(text: formatDeveloperLogEntry(entry)));
  if (!context.mounted) {
    return;
  }
  ScaffoldMessenger.of(context).showSnackBar(
    const SnackBar(content: Text('Log line copied')),
  );
}

Future<void> copyDeveloperLogs(
  BuildContext context,
  List<RuntimeLogEntry> logs,
) async {
  await Clipboard.setData(ClipboardData(text: formatDeveloperLogs(logs)));
  if (!context.mounted) {
    return;
  }
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(content: Text('${logs.length} log lines copied')),
  );
}

String formatDeveloperLogs(List<RuntimeLogEntry> logs) {
  return logs.map(formatDeveloperLogEntry).join('\n\n---\n\n');
}

String formatDeveloperLogSource(RuntimeLogSource source) {
  final parts = <String>[
    source.kind,
    source.exists ? 'ok' : 'missing',
    source.path,
    if (source.exists) '${source.size} bytes',
    if (source.modified.trim().isNotEmpty) 'modified ${source.modified}',
    if (source.error.trim().isNotEmpty) 'error ${source.error}',
  ];
  return parts.where((part) => part.trim().isNotEmpty).join(' · ');
}

String formatDeveloperLogEntry(RuntimeLogEntry entry) {
  final fields = <String>[
    if (entry.timestamp.trim().isNotEmpty) 'timestamp: ${entry.timestamp}',
    if (entry.level.trim().isNotEmpty) 'level: ${entry.level}',
    if (entry.kind.trim().isNotEmpty) 'kind: ${entry.kind}',
    if (entry.source.trim().isNotEmpty) 'source: ${entry.source}',
    if (entry.message.trim().isNotEmpty) 'message: ${entry.message}',
    if (entry.line.trim().isNotEmpty) 'raw: ${entry.line}',
  ];
  return fields.join('\n');
}

String toolOutputPreview(RuntimeTool tool) {
  final raw = tool.output.trim();
  if (raw.isEmpty) {
    return '';
  }
  final parsed = _decodeToolMap(raw);
  if (parsed.isEmpty) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        return '';
      }
      if (decoded is List) {
        return '${decoded.length} items';
      }
      return _friendlyToolValue(decoded);
    } catch (_) {
      // Plain text output is already user-facing.
    }
    return raw;
  }
  final simple = simplifyToolName(tool.name);
  if (tool.isError) {
    return _firstToolString(parsed, const [
          'error',
          'message',
          'detail',
          'stderr',
        ]) ??
        _genericToolOutputPreview(parsed);
  }
  if (simple == 'terminal') {
    return _bashToolOutputPreview(parsed);
  }
  if (simple == 'read') {
    return _readToolOutputPreview(parsed);
  }
  if (simple == 'search') {
    return _searchToolOutputPreview(parsed);
  }
  if (simple == 'write' || simple == 'edit' || simple == 'create') {
    return _fileChangeToolOutputPreview(tool, parsed);
  }
  if (simple == 'todo') {
    return _todoToolOutputPreview(parsed);
  }
  if (simple == 'video') {
    return _videoToolOutputPreview(parsed);
  }
  return _genericToolOutputPreview(parsed);
}

String _bashToolOutputPreview(Map<String, dynamic> parsed) {
  final parts = <String>[];
  final status = _toolStatusLabel(
    RuntimeTool(
      id: '',
      name: 'bash',
      input: '',
      output: '',
      isError: false,
      running: false,
    ),
    parsed,
  );
  if (status.isNotEmpty) {
    parts.add(status);
  }
  final stdout = _string(parsed['stdout']).trimRight();
  final stderr = _string(parsed['stderr']).trimRight();
  if (stdout.isNotEmpty) {
    parts.add('stdout ${_lineCount(stdout)} lines');
  }
  if (stderr.isNotEmpty) {
    parts.add('stderr ${_lineCount(stderr)} lines');
  }
  final duration = _toolDurationLabel(parsed);
  if (duration.isNotEmpty) {
    parts.add(duration);
  }
  return parts.join(' · ');
}

String _readToolOutputPreview(Map<String, dynamic> parsed) {
  final file = _jsonMap(parsed['file']);
  final source = file.isNotEmpty ? file : parsed;
  final path =
      _firstToolString(source, const ['path', 'filePath', 'file_path']);
  final count = _int(source['numLines'], fallback: _int(source['num_lines']));
  final start = _int(source['startLine'], fallback: _int(source['start_line']));
  if (path != null && count > 0) {
    final first = start <= 0 ? 1 : start;
    return '$path · lines $first-${first + count - 1}';
  }
  return path ?? _genericToolOutputPreview(parsed);
}

String _searchToolOutputPreview(Map<String, dynamic> parsed) {
  final matches =
      _int(parsed['numMatches'], fallback: _int(parsed['num_matches']));
  final files = _int(parsed['numFiles'], fallback: _int(parsed['num_files']));
  if (matches > 0 || files > 0) {
    return '$matches matches in $files files';
  }
  final count = _int(parsed['count'], fallback: _int(parsed['total']));
  if (count > 0) {
    return '$count results';
  }
  return _genericToolOutputPreview(parsed);
}

String _fileChangeToolOutputPreview(
  RuntimeTool tool,
  Map<String, dynamic> parsed,
) {
  final path =
      _firstToolString(parsed, const ['path', 'filePath', 'file_path']) ??
          buildToolLineSummary(tool).filePath;
  final totals = _toolChangeTotals(tool);
  final simple = simplifyToolName(tool.name);
  final verb = simple == 'edit'
      ? 'updated'
      : simple == 'create'
          ? 'created'
          : 'written';
  final parts = <String>[
    if (path.trim().isNotEmpty) path else 'file',
    verb,
  ];
  if (totals.added > 0 || totals.removed > 0) {
    parts.add('+${totals.added} -${totals.removed}');
  }
  return parts.join(' · ');
}

String _todoToolOutputPreview(Map<String, dynamic> parsed) {
  final todos = [
    ..._list(parsed['newTodos']),
    ..._list(parsed['new_todos']),
    ..._list(parsed['todos']),
  ];
  if (todos.isEmpty) {
    return _genericToolOutputPreview(parsed);
  }
  final completed = todos.where((item) {
    final status = _string(_jsonMap(item)['status']).toLowerCase();
    return status.contains('complete') || status == 'done';
  }).length;
  return 'todos updated · $completed/${todos.length} done';
}

String _videoToolOutputPreview(Map<String, dynamic> parsed) {
  final parts = <String>[];
  final action = _firstToolString(parsed, const ['action', 'mode']);
  final status = _firstToolString(parsed, const ['status']);
  final output = _firstToolString(parsed, const ['output_path', 'output']);
  if (action != null) {
    parts.add(action);
  }
  if (status != null) {
    parts.add(status);
  }
  if (output != null) {
    parts.add(output);
  }
  return parts.isEmpty ? _genericToolOutputPreview(parsed) : parts.join(' · ');
}

String _genericToolOutputPreview(Map<String, dynamic> parsed) {
  final priority = <String>[
    'message',
    'status',
    'summary',
    'result',
    'error',
    'path',
    'filePath',
    'output_path',
    'url',
    'id',
  ];
  final lines = <String>[];
  final used = <String>{};
  void addKey(String key) {
    if (used.contains(key) || !parsed.containsKey(key)) {
      return;
    }
    final summary = _summarizeToolValue(parsed[key]);
    if (summary.isEmpty) {
      return;
    }
    used.add(key);
    lines.add('${_humanizeToolKey(key)} $summary');
  }

  for (final key in priority) {
    addKey(key);
  }
  for (final key in parsed.keys) {
    if (lines.length >= 5) {
      break;
    }
    addKey(key);
  }
  return lines.join(' · ');
}

String _summarizeToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    if (trimmed.contains('\n')) {
      return '${_lineCount(trimmed)} lines';
    }
    return previewText(trimmed, max: 72);
  }
  if (value is num || value is bool) {
    return value.toString();
  }
  if (value is List) {
    return '${value.length} items';
  }
  if (value is Map) {
    return '${value.length} fields';
  }
  return previewText(value.toString(), max: 72);
}

String _humanizeToolKey(String key) {
  return key.replaceAll('_', ' ').replaceAllMapped(RegExp(r'([a-z])([A-Z])'),
      (match) {
    return '${match.group(1)} ${match.group(2)}';
  }).toLowerCase();
}

String? _firstToolString(Map<String, dynamic> parsed, List<String> keys) {
  for (final key in keys) {
    final value = _string(parsed[key]).trim();
    if (value.isNotEmpty) {
      return value;
    }
  }
  return null;
}

void showToolFullDetailDialog(BuildContext context, RuntimeTool tool) {
  final data = toolFullData(tool);
  showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      backgroundColor: _surface,
      title: Text(
        buildToolLineSummary(tool).title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: _text),
      ),
      content: SizedBox(
        width: 720,
        height: 520,
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xff11151f),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: _line),
          ),
          child: SingleChildScrollView(
            child: SelectableText(
              data,
              style: const TextStyle(
                color: _terminalText,
                fontSize: 12,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ),
      ),
      actions: [
        TextButton.icon(
          onPressed: () => copyToolFullData(context, tool),
          icon: const Icon(Icons.copy, size: 15),
          label: const Text('Copy details'),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Close'),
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
              status: _todoStatus(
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

TodoStatus _todoStatus(String raw) {
  final status = raw.toLowerCase().replaceAll('-', '_');
  if (status.contains('complete') || status == 'done') {
    return TodoStatus.completed;
  }
  if (status.contains('progress') ||
      status == 'running' ||
      status == 'active') {
    return TodoStatus.inProgress;
  }
  return TodoStatus.pending;
}

String toolTitle(RuntimeTool tool) {
  final name = simplifyToolName(tool.name);
  final meta = summarizeToolInput(tool.input);
  if (meta.isEmpty) {
    return name;
  }
  if (_looksLikePath(meta)) {
    final verb = switch (name) {
      'read' => 'read',
      'edit' => 'edit',
      'write' => 'write',
      'create' => 'create',
      _ => name,
    };
    return '$verb ${_basename(meta)}';
  }
  return name;
}

String simplifyToolName(String raw) {
  final name = raw.trim().toLowerCase();
  if (name.contains('edit')) {
    return 'edit';
  }
  if (name.contains('write')) {
    return 'write';
  }
  if (name.contains('create') && name.contains('file')) {
    return 'create';
  }
  if (name.contains('read') || name.contains('open')) {
    return 'read';
  }
  if (name == 'run' ||
      name.startsWith('run_') ||
      name.contains('terminal') ||
      name.contains('bash') ||
      name.contains('shell') ||
      name.contains('exec')) {
    return 'terminal';
  }
  if (name.contains('search') || name == 'rg') {
    return 'search';
  }
  if (name.contains('todo') || name.contains('plan')) {
    return 'todo';
  }
  return raw.trim().isEmpty ? 'tool' : raw.trim();
}

IconData toolIcon(String name, String input) {
  final simple = simplifyToolName(name);
  return switch (simple) {
    'edit' => Icons.edit_outlined,
    'write' => Icons.note_add_outlined,
    'create' => Icons.note_add_outlined,
    'read' => Icons.description_outlined,
    'terminal' => Icons.terminal,
    'search' => Icons.search,
    'todo' => Icons.task_alt,
    _ => Icons.extension_outlined,
  };
}

String previewText(String raw, {int max = 120}) {
  final compact = raw.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}...';
}

double contextProgressPercent({required int used, required int max}) {
  if (max <= 0) {
    return 0;
  }
  return (used / max).clamp(0.0, 1.0).toDouble();
}

String formatContextTokens(int tokens) {
  if (tokens >= 1000000) {
    final value = tokens / 1000000;
    return '${value.toStringAsFixed(value >= 10 ? 0 : 1)}m';
  }
  if (tokens >= 1000) {
    return '${(tokens / 1000).round()}k';
  }
  return tokens.toString();
}

String assistantTurnStatusLabel(ChatMessage message, DateTime now) {
  final prefix = message.turnDone ? 'Worked' : 'Working';
  return '$prefix for ${formatTurnDuration(message.elapsed(now))}';
}

String formatTurnDuration(Duration duration) {
  if (duration.isNegative) {
    duration = Duration.zero;
  }
  final milliseconds = duration.inMilliseconds;
  if (milliseconds < 1000) {
    return '${milliseconds}ms';
  }
  if (duration.inMinutes < 1) {
    return '${(milliseconds / 1000).toStringAsFixed(1)}s';
  }
  if (duration.inHours < 1) {
    return '${duration.inMinutes}m ${duration.inSeconds.remainder(60)}s';
  }
  return '${duration.inHours}h ${duration.inMinutes.remainder(60)}m';
}

List<String> extractToolPaths(String raw) {
  final paths = <String>{};
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  try {
    _collectPaths(jsonDecode(trimmed), paths);
  } catch (_) {
    for (final match in RegExp(
      r'((?:[\w.-]+/)+[\w.@-]+\.[A-Za-z0-9]+)',
    ).allMatches(trimmed)) {
      paths.add(match.group(1)!);
    }
  }
  return paths.take(12).toList();
}

void _collectPaths(Object? value, Set<String> paths) {
  if (value is Map) {
    for (final entry in value.entries) {
      final key = entry.key.toString().toLowerCase();
      final item = entry.value;
      if ((key.contains('path') || key == 'file') && item != null) {
        final text = item.toString();
        if (_looksLikePath(text)) {
          paths.add(text);
        }
      }
      _collectPaths(item, paths);
    }
  } else if (value is List) {
    for (final item in value) {
      _collectPaths(item, paths);
    }
  } else if (value is String && _looksLikePath(value)) {
    paths.add(value);
  }
}

bool _looksLikePath(String value) {
  return value.contains('/') ||
      RegExp(r'\.(go|dart|ts|tsx|js|jsx|py|md|json|yaml|yml|toml|rs|css|html)$')
          .hasMatch(value);
}

bool _hasPatchChangeInput(String raw) {
  return _patchToolFilePath(raw).isNotEmpty;
}

String _patchToolFilePath(String raw) {
  final match = RegExp(
    r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    multiLine: true,
  ).firstMatch(raw);
  return match?.group(1)?.trim() ?? '';
}

String _patchToolVerb(String raw) {
  final match = RegExp(
    r'^\*\*\* (Add|Update|Delete) File:',
    multiLine: true,
  ).firstMatch(raw);
  return switch (match?.group(1)) {
    'Add' => 'created',
    'Update' => 'edited',
    'Delete' => 'deleted',
    _ => '',
  };
}

String _basename(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}

String terminalPrompt(String cwd) {
  final base = _basename(cwd.trim());
  return base.isEmpty ? '~' : base;
}

String stripAnsiCodes(String input) {
  return input.replaceAll(RegExp(r'\x1B\[[0-9;]*m'), '');
}

List<TextSpan> ansiTextSpans(String input, {required Color fallbackColor}) {
  final spans = <TextSpan>[];
  final matcher = RegExp(r'\x1B\[([0-9;]*)m');
  var cursor = 0;
  var color = fallbackColor;
  var bold = false;

  void appendText(String text) {
    if (text.isEmpty) {
      return;
    }
    spans.add(TextSpan(
      text: text,
      style: TextStyle(
        color: color,
        fontWeight: bold ? FontWeight.w800 : FontWeight.w400,
      ),
    ));
  }

  for (final match in matcher.allMatches(input)) {
    appendText(input.substring(cursor, match.start));
    final codes = (match.group(1) ?? '0')
        .split(';')
        .where((part) => part.trim().isNotEmpty)
        .map((part) => int.tryParse(part) ?? 0);
    for (final code in codes) {
      if (code == 0) {
        color = fallbackColor;
        bold = false;
      } else if (code == 1) {
        bold = true;
      } else if (code == 22) {
        bold = false;
      } else {
        color = _ansiColor(code) ?? color;
      }
    }
    cursor = match.end;
  }
  appendText(input.substring(cursor));
  return spans.isEmpty ? [TextSpan(text: stripAnsiCodes(input))] : spans;
}

Color? _ansiColor(int code) {
  return switch (code) {
    30 || 90 => const Color(0xff6f7787),
    31 || 91 => _red,
    32 || 92 => _green,
    33 || 93 => _yellow,
    34 || 94 => _blue,
    35 || 95 => const Color(0xffc084fc),
    36 || 96 => const Color(0xff67e8f9),
    37 || 97 => _terminalText,
    _ => null,
  };
}

enum MessageRole { user, assistant }

enum ConversationElementKind { text, tool, ask }

class ChatConversation {
  ChatConversation({
    required this.id,
    required this.title,
    this.context,
    this.status = 'ready',
  });

  final String id;
  final String title;
  final messages = <ChatMessage>[];
  final toolFeed = <RuntimeTool>[];
  List<QueuedChatInput> queuedInputs = const [];
  StreamSubscription<RuntimeEvent>? activeTurnSubscription;
  Completer<void>? activeTurnDone;
  ChatMessage? activeAssistant;
  RuntimeContext? context;
  bool busy = false;
  bool stopRequested = false;
  String status;

  int get userCount =>
      messages.where((message) => message.role == MessageRole.user).length;

  int get assistantCount =>
      messages.where((message) => message.role == MessageRole.assistant).length;

  int get messageCount => userCount + assistantCount;

  String get resolvedTitle {
    for (final message in messages) {
      if (message.role == MessageRole.user && message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 72);
      }
    }
    return title;
  }

  String get preview {
    for (final message in messages.reversed) {
      if (message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 140);
      }
    }
    if (busy) {
      return status;
    }
    return 'No messages yet';
  }

  bool get hasLiveWork => busy || queuedInputs.isNotEmpty;

  bool get canStop => busy && activeTurnSubscription != null;
}

class ConversationElement {
  ConversationElement.text(this.text)
      : kind = ConversationElementKind.text,
        toolKey = '',
        tool = null,
        ask = null;

  ConversationElement.tool(RuntimeTool value)
      : kind = ConversationElementKind.tool,
        text = '',
        toolKey = value.key,
        tool = value,
        ask = null;

  ConversationElement.ask(RuntimeAsk value)
      : kind = ConversationElementKind.ask,
        text = '',
        toolKey = '',
        tool = null,
        ask = value;

  final ConversationElementKind kind;
  final String toolKey;
  String text;
  RuntimeTool? tool;
  RuntimeAsk? ask;
}

class ChatMessage {
  ChatMessage.user(this.text, {DateTime? startedAt})
      : role = MessageRole.user,
        turnDone = true,
        startedAt = startedAt ?? DateTime.now() {
    completedAt = this.startedAt;
  }

  ChatMessage.assistant(this.text, {this.turnDone = true, DateTime? startedAt})
      : role = MessageRole.assistant,
        startedAt = startedAt ?? DateTime.now() {
    if (turnDone) {
      completedAt = this.startedAt;
    }
  }

  final MessageRole role;
  final DateTime startedAt;
  String text;
  bool turnDone;
  DateTime? completedAt;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];
  final elements = <ConversationElement>[];

  Duration elapsed([DateTime? now]) {
    final end = completedAt ?? now ?? DateTime.now();
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markTurnDone([DateTime? at]) {
    turnDone = true;
    completedAt ??= at ?? DateTime.now();
  }

  List<ConversationElement> get displayElements {
    if (elements.isNotEmpty) {
      return List<ConversationElement>.unmodifiable(elements);
    }
    return [
      if (text.trim().isNotEmpty) ConversationElement.text(text),
      for (final tool in tools.values) ConversationElement.tool(tool),
      for (final ask in asks) ConversationElement.ask(ask),
    ];
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    text += value;
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.text) {
      last.text += value;
      return;
    }
    elements.add(ConversationElement.text(value));
  }

  void setText(String value) {
    text = value;
    if (value.trim().isEmpty) {
      return;
    }
    elements.add(ConversationElement.text(value));
  }

  void insertTextBeforeToolsWhenEmpty(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    if (text.trim().isNotEmpty) {
      appendText(value);
      return;
    }
    text = value;
    if (elements.isNotEmpty &&
        elements.first.kind == ConversationElementKind.text) {
      elements.first.text = value + elements.first.text;
      return;
    }
    elements.insert(0, ConversationElement.text(value));
  }

  void upsertTool(RuntimeTool tool) {
    final merged = mergeRuntimeTool(tools[tool.key], tool);
    tools[merged.key] = merged;
    for (final element in elements) {
      if (element.kind == ConversationElementKind.tool &&
          element.toolKey == merged.key) {
        element.tool = merged;
        return;
      }
    }
    elements.add(ConversationElement.tool(merged));
  }

  void appendAsk(RuntimeAsk ask) {
    asks.add(ask);
    elements.add(ConversationElement.ask(ask));
  }
}

class ChatAttachment {
  ChatAttachment({
    required this.path,
    required this.name,
    required this.isImage,
  });

  factory ChatAttachment.fromPath(String path) {
    final cleanPath = path.trim();
    return ChatAttachment(
      path: cleanPath,
      name: _basename(cleanPath),
      isImage: isImageAttachmentPath(cleanPath),
    );
  }

  final String path;
  final String name;
  final bool isImage;

  String get kind => isImage ? 'image' : 'file';
}

class QueuedChatInput {
  QueuedChatInput({
    required this.id,
    required this.input,
    required this.displayText,
    required this.attachments,
  });

  final int id;
  final String input;
  final String displayText;
  final List<ChatAttachment> attachments;

  String get preview {
    final text = displayText.trim().isEmpty ? input : displayText;
    return previewText(text, max: 140);
  }
}

String composePromptWithAttachments(
  String text,
  List<ChatAttachment> attachments,
) {
  final buffer = StringBuffer();
  final trimmed = text.trim();
  if (trimmed.isNotEmpty) {
    buffer.writeln(trimmed);
  }
  if (attachments.isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.writeln('Attached files:');
    for (final attachment in attachments) {
      buffer.writeln(
        '- ${attachment.kind} "${attachment.name}": ${attachment.path}',
      );
    }
    buffer.writeln();
    buffer.write(
      'Use these local file paths as attachments for this request. '
      'Inspect image paths when visual context is needed.',
    );
  }
  return buffer.toString().trimRight();
}

bool isImageAttachmentPath(String path) {
  final lower = path.toLowerCase();
  return lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp') ||
      lower.endsWith('.bmp') ||
      lower.endsWith('.heic') ||
      lower.endsWith('.heif') ||
      lower.endsWith('.tif') ||
      lower.endsWith('.tiff');
}

class TasteCodeApi {
  TasteCodeApi({
    required String baseUrl,
    http.Client? client,
    http.Client Function()? streamClientFactory,
  })  : baseUrl = baseUrl.replaceAll(RegExp(r'/+$'), ''),
        _client = client ?? http.Client(),
        _streamClientFactory = streamClientFactory ?? http.Client.new;

  final String baseUrl;
  final http.Client _client;
  final http.Client Function() _streamClientFactory;

  Future<RuntimeSession> fetchSession() async {
    final response = await _client.get(_uri('/api/session'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSession.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<FileEntry> fetchFiles({int depth = 3}) async {
    final response = await _client.get(_uri('/api/files?depth=$depth'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return FileEntry.fromJson(_jsonMap(body['root']));
  }

  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory() async {
    final response = await _client.get(_uri('/api/chat-history'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['history'])
        .map((item) => ProjectChatHistoryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<TodoListItem>> fetchTodos() async {
    final response = await _client.get(_uri('/api/todos'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['todos'])
        .map((item) => TodoListItem.fromJson(_jsonMap(item)))
        .where((todo) => todo.content.trim().isNotEmpty)
        .toList();
  }

  Future<List<PluginSummaryItem>> fetchPlugins() async {
    final response = await _client.get(_uri('/api/plugins'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<PluginSummaryItem>> setPluginEnabled(
    String id,
    bool enabled,
  ) async {
    final response = await _client.post(
      _uri('/api/plugins/${Uri.encodeComponent(id)}/enabled'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeDiff> fetchDiff() async {
    final response = await _client.get(_uri('/api/diff'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeDiff.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeLogSnapshot> fetchLogs({int limit = 600}) async {
    final response = await _client.get(_uri('/api/logs?limit=$limit'));
    if (response.statusCode == 404) {
      return RuntimeLogSnapshot.endpointUnavailable();
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeLogSnapshot.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeTerminal>> fetchTerminals() async {
    final response = await _client.get(_uri('/api/terminals'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['terminals'])
        .map((item) => RuntimeTerminal.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeTerminal> createTerminal({String? name, String? cwd}) async {
    final body = <String, String>{};
    final trimmedName = name?.trim() ?? '';
    if (trimmedName.isNotEmpty) {
      body['name'] = trimmedName;
    }
    final trimmedCWD = cwd?.trim() ?? '';
    if (trimmedCWD.isNotEmpty) {
      body['cwd'] = trimmedCWD;
    }
    final response = await _client.post(
      _uri('/api/terminals'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeTerminal.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Uri terminalWebSocketUri(String terminalId) {
    final uri = _uri('/api/terminals/${Uri.encodeComponent(terminalId)}/ws');
    return uri.replace(scheme: uri.scheme == 'https' ? 'wss' : 'ws');
  }

  Future<TerminalEvent> runTerminalCommand(
      String terminalId, String command) async {
    final response = await _client.post(
      _uri('/api/terminals/$terminalId/run'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'command': command}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TerminalEvent.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Stream<RuntimeEvent> streamTurn(String input, {String? chatId}) async* {
    final body = <String, String>{'input': input};
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final request = http.Request('POST', _uri('/api/turn'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode(body);
    final streamClient = _streamClientFactory();
    try {
      final response = await streamClient.send(request);
      if (response.statusCode != 200) {
        final body = await response.stream.bytesToString();
        throw TasteCodeApiException(response.statusCode, body);
      }
      await for (final line in response.stream
          .transform(utf8.decoder)
          .transform(const LineSplitter())) {
        final trimmed = line.trim();
        if (trimmed.isEmpty) {
          continue;
        }
        yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(trimmed)));
      }
    } finally {
      streamClient.close();
    }
  }

  Future<RuntimeSettings> fetchSettings() async {
    final response = await _client.get(_uri('/api/settings'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updateSettings(RuntimeSettings settings) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(settings.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updatePermissionMode(String permissionMode) async {
    final current = await fetchSettings();
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(RuntimeSettings(
        webUI: current.webUI,
        permissionMode: normalizePermissionMode(permissionMode),
      ).toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    if (!body.containsKey('permissionMode')) {
      throw TasteCodeApiException(
        426,
        'Runtime server accepted settings but does not support permissionMode updates. Restart the TasteCode web runtime with the latest build.',
      );
    }
    return RuntimeSettings.fromJson(body);
  }

  Future<void> answerAsk(String id, String answer) async {
    final response = await _client.post(
      _uri('/api/ask/$id'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'answer': answer}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Uri _uri(String path) => Uri.parse('$baseUrl$path');

  void dispose() {
    _client.close();
  }
}

class TasteCodeApiException implements Exception {
  TasteCodeApiException(this.statusCode, this.body);

  final int statusCode;
  final String body;

  @override
  String toString() => 'HTTP $statusCode: $body';
}

class RuntimeSettings {
  RuntimeSettings({required this.webUI, required this.permissionMode});

  factory RuntimeSettings.fromJson(Map<String, dynamic> json) {
    return RuntimeSettings(
      webUI: WebUISettings.fromJson(_jsonMap(json['webUI'])),
      permissionMode: normalizePermissionMode(
        _string(
          json['permissionMode'],
          fallback: _permissionModeDangerFullAccess,
        ),
      ),
    );
  }

  final WebUISettings webUI;
  final String permissionMode;

  Map<String, dynamic> toJson() => {
        'webUI': webUI.toJson(),
        'permissionMode': normalizePermissionMode(permissionMode),
      };
}

class WebUISettings {
  WebUISettings({
    required this.host,
    required this.port,
    required this.readHeaderTimeoutMs,
    required this.fileTreeDefaultDepth,
    required this.fileTreeMaxDepth,
    required this.chatHistoryLimit,
  });

  factory WebUISettings.defaults() => WebUISettings(
        host: '127.0.0.1',
        port: 8765,
        readHeaderTimeoutMs: 15000,
        fileTreeDefaultDepth: 2,
        fileTreeMaxDepth: 5,
        chatHistoryLimit: 80,
      );

  factory WebUISettings.fromJson(Map<String, dynamic> json) {
    final defaults = WebUISettings.defaults();
    return WebUISettings(
      host: _string(json['host'], fallback: defaults.host),
      port: _int(json['port'], fallback: defaults.port),
      readHeaderTimeoutMs: _int(json['readHeaderTimeoutMs'],
          fallback: defaults.readHeaderTimeoutMs),
      fileTreeDefaultDepth: _int(json['fileTreeDefaultDepth'],
          fallback: defaults.fileTreeDefaultDepth),
      fileTreeMaxDepth:
          _int(json['fileTreeMaxDepth'], fallback: defaults.fileTreeMaxDepth),
      chatHistoryLimit:
          _int(json['chatHistoryLimit'], fallback: defaults.chatHistoryLimit),
    );
  }

  final String host;
  final int port;
  final int readHeaderTimeoutMs;
  final int fileTreeDefaultDepth;
  final int fileTreeMaxDepth;
  final int chatHistoryLimit;

  Map<String, dynamic> toJson() => {
        'host': host,
        'port': port,
        'readHeaderTimeoutMs': readHeaderTimeoutMs,
        'fileTreeDefaultDepth': fileTreeDefaultDepth,
        'fileTreeMaxDepth': fileTreeMaxDepth,
        'chatHistoryLimit': chatHistoryLimit,
      };
}

class RuntimeSession {
  RuntimeSession({
    required this.model,
    required this.provider,
    required this.sessionId,
    required this.autosavePath,
    required this.permissionMode,
    required this.cwd,
    required this.providerHealth,
    required this.providerError,
    required this.contextUsed,
    required this.contextMax,
  });

  factory RuntimeSession.fromJson(Map<String, dynamic> json) {
    return RuntimeSession(
      model: _string(json['model']),
      provider: _string(json['provider']),
      sessionId: _string(json['sessionId']),
      autosavePath: _string(json['autosavePath']),
      permissionMode: normalizePermissionMode(_string(
        json['permissionMode'],
        fallback: _permissionModeDangerFullAccess,
      )),
      cwd: _string(json['cwd']),
      providerHealth: _string(json['providerHealth']),
      providerError: _string(json['providerError']),
      contextUsed: _int(json['contextUsed']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final String sessionId;
  final String autosavePath;
  final String permissionMode;
  final String cwd;
  final String providerHealth;
  final String providerError;
  final int contextUsed;
  final int contextMax;

  RuntimeSession copyWith({
    String? model,
    String? provider,
    int? contextMax,
    String? permissionMode,
  }) {
    return RuntimeSession(
      model: model ?? this.model,
      provider: provider ?? this.provider,
      sessionId: sessionId,
      autosavePath: autosavePath,
      permissionMode: permissionMode ?? this.permissionMode,
      cwd: cwd,
      providerHealth: providerHealth,
      providerError: providerError,
      contextUsed: contextUsed,
      contextMax: contextMax ?? this.contextMax,
    );
  }
}

class FileEntry {
  FileEntry({
    required this.name,
    required this.path,
    required this.isDir,
    required this.children,
  });

  factory FileEntry.fromJson(Map<String, dynamic> json) {
    return FileEntry(
      name: _string(json['name'], fallback: 'workspace'),
      path: _string(json['path']),
      isDir: _bool(json['isDir']),
      children: _list(json['children'])
          .map((item) => FileEntry.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String name;
  final String path;
  final bool isDir;
  final List<FileEntry> children;
}

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required this.chatId,
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.userCount,
    required this.assistantCount,
    required this.messageCount,
    required this.active,
    required this.running,
    required this.status,
  });

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    return ProjectChatHistoryItem(
      chatId: _string(json['chatId']),
      title: _string(json['title'], fallback: 'Untitled chat'),
      preview: _string(json['preview']),
      turnCount: _int(json['turnCount']),
      userCount: _int(json['userCount'], fallback: _int(json['turnCount'])),
      assistantCount: _int(json['assistantCount']),
      messageCount: _int(json['messageCount']),
      active: _bool(json['active']),
      running: false,
      status: '',
    );
  }

  factory ProjectChatHistoryItem.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    return ProjectChatHistoryItem(
      chatId: chat.id,
      title: chat.resolvedTitle,
      preview: chat.preview,
      turnCount: chat.userCount,
      userCount: chat.userCount,
      assistantCount: chat.assistantCount,
      messageCount: chat.messageCount,
      active: active,
      running: chat.hasLiveWork,
      status: chat.status,
    );
  }

  final String chatId;
  final String title;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final bool active;
  final bool running;
  final String status;
}

class PluginSummaryItem {
  PluginSummaryItem({
    required this.id,
    required this.name,
    required this.version,
    required this.description,
    required this.kind,
    required this.enabled,
    required this.state,
    required this.lastError,
    required this.toolCount,
    required this.root,
  });

  factory PluginSummaryItem.fromJson(Map<String, dynamic> json) {
    return PluginSummaryItem(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['id'])),
      version: _string(json['version']),
      description: _string(json['description']),
      kind: _string(json['kind']),
      enabled: _bool(json['enabled']),
      state: _string(json['state']),
      lastError: _string(json['lastError']),
      toolCount: _int(json['toolCount']),
      root: _string(json['root']),
    );
  }

  final String id;
  final String name;
  final String version;
  final String description;
  final String kind;
  final bool enabled;
  final String state;
  final String lastError;
  final int toolCount;
  final String root;
}

class RuntimeDiff {
  RuntimeDiff({
    required this.diff,
    required this.hasChanges,
    required this.truncated,
    required this.error,
  });

  factory RuntimeDiff.fromJson(Map<String, dynamic> json) {
    return RuntimeDiff(
      diff: _string(json['diff']),
      hasChanges: _bool(json['hasChanges']),
      truncated: _bool(json['truncated']),
      error: _string(json['error']),
    );
  }

  final String diff;
  final bool hasChanges;
  final bool truncated;
  final String error;
}

class RuntimeEvent {
  RuntimeEvent(this.data);

  factory RuntimeEvent.fromJson(Map<String, dynamic> json) =>
      RuntimeEvent(json);

  final Map<String, dynamic> data;

  String get type => _string(data['type']);
  String get text => _string(data['text']);
  String get error => _string(data['error']);
  RuntimeTool? get tool => data['tool'] == null
      ? null
      : RuntimeTool.fromJson(_jsonMap(data['tool']));
  RuntimeAsk? get ask =>
      data['ask'] == null ? null : RuntimeAsk.fromJson(_jsonMap(data['ask']));
  RuntimeContext? get context => data['context'] == null
      ? null
      : RuntimeContext.fromJson(_jsonMap(data['context']));
  RuntimeTokenSpeed? get tokenSpeed => data['tokenSpeed'] == null
      ? null
      : RuntimeTokenSpeed.fromJson(_jsonMap(data['tokenSpeed']));
  RuntimeCompaction? get compaction => data['compaction'] == null
      ? null
      : RuntimeCompaction.fromJson(_jsonMap(data['compaction']));
  RuntimeWorkforce? get workforce => data['workforce'] == null
      ? null
      : RuntimeWorkforce.fromJson(_jsonMap(data['workforce']));
  RuntimeProvider? get provider => data['provider'] == null
      ? null
      : RuntimeProvider.fromJson(_jsonMap(data['provider']));
  RuntimeSubmitResult? get result => data['result'] == null
      ? null
      : RuntimeSubmitResult.fromJson(_jsonMap(data['result']));
}

class RuntimeTool {
  RuntimeTool({
    required this.id,
    required this.name,
    required this.input,
    required this.output,
    required this.isError,
    required this.running,
  });

  factory RuntimeTool.fromJson(Map<String, dynamic> json) {
    return RuntimeTool(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'tool'),
      input: _string(json['input']),
      output: _string(json['output']),
      isError: _bool(json['isError']),
      running: _bool(json['running']),
    );
  }

  final String id;
  final String name;
  final String input;
  final String output;
  final bool isError;
  final bool running;

  String get key => id.isEmpty ? name : id;
  String get displayName {
    final meta = summarizeToolInput(input);
    return meta.isEmpty ? name : '$name $meta';
  }

  String get shortOutput {
    final trimmed = output.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed.length > 42 ? '${trimmed.substring(0, 42)}...' : trimmed;
  }
}

RuntimeTool mergeRuntimeTool(RuntimeTool? previous, RuntimeTool incoming) {
  if (previous == null) {
    return incoming;
  }
  return RuntimeTool(
    id: incoming.id.isNotEmpty ? incoming.id : previous.id,
    name: incoming.name.isNotEmpty && incoming.name != 'tool'
        ? incoming.name
        : previous.name,
    input: incoming.input.trim().isNotEmpty ? incoming.input : previous.input,
    output:
        incoming.output.trim().isNotEmpty ? incoming.output : previous.output,
    isError: incoming.isError || previous.isError,
    running: incoming.running,
  );
}

class EmbeddedTerminalSession {
  EmbeddedTerminalSession({
    required this.id,
    required this.name,
    required this.cwd,
  })  : terminal = Terminal(
          maxLines: 10000,
          platform: currentTerminalTargetPlatform(),
        ),
        controller = TerminalController();

  final String id;
  final String name;
  final String cwd;
  final Terminal terminal;
  final TerminalController controller;

  io.WebSocket? _socket;
  StreamSubscription<dynamic>? _socketSubscription;
  bool running = false;
  bool _disposed = false;
  String title = '';

  Future<void> connect(
    TasteCodeApi api, {
    required ValueChanged<int> onExit,
  }) async {
    final socket =
        await io.WebSocket.connect(api.terminalWebSocketUri(id).toString());
    if (_disposed) {
      await socket.close();
      return;
    }
    _socket = socket;
    running = true;
    terminal.onTitleChange = (value) {
      title = value;
    };
    terminal.onOutput = (data) {
      _send({'type': 'input', 'data': data});
    };
    terminal.onResize = (width, height, pixelWidth, pixelHeight) {
      _send({'type': 'resize', 'cols': width, 'rows': height});
    };
    _socketSubscription = socket.listen(
      (message) {
        _handleMessage(message, onExit);
      },
      onError: (Object error) {
        if (_disposed) {
          return;
        }
        running = false;
        terminal.write('\r\n[terminal disconnected]\r\n');
        onExit(-1);
      },
      onDone: () {
        if (_disposed || !running) {
          return;
        }
        running = false;
        onExit(-1);
      },
    );
  }

  void _handleMessage(Object? message, ValueChanged<int> onExit) {
    final text = message is String
        ? message
        : message is List<int>
            ? utf8.decode(message)
            : '';
    if (text.isEmpty) {
      return;
    }
    final Map<String, dynamic> decoded;
    try {
      decoded = _jsonMap(jsonDecode(text));
    } catch (_) {
      return;
    }
    final type = _string(decoded['type']);
    switch (type) {
      case 'output':
        terminal.write(_string(decoded['data']));
        break;
      case 'exit':
        final code = _int(decoded['exitCode']);
        running = false;
        terminal.onOutput = null;
        terminal.write('\r\n[process exited with code $code]\r\n');
        onExit(code);
        break;
      case 'error':
        final error = _string(decoded['error'], fallback: 'terminal error');
        terminal.write('\r\n[$error]\r\n');
        break;
    }
  }

  void _send(Map<String, Object?> message) {
    final socket = _socket;
    if (socket == null || socket.readyState != io.WebSocket.open) {
      return;
    }
    socket.add(jsonEncode(message));
  }

  void clear() {
    terminal.buffer.clear();
    terminal.buffer.setCursor(0, 0);
  }

  void dispose() {
    _disposed = true;
    terminal.onOutput = null;
    terminal.onResize = null;
    unawaited(_socketSubscription?.cancel());
    unawaited(_socket?.close());
    running = false;
  }
}

TerminalTargetPlatform currentTerminalTargetPlatform() {
  if (io.Platform.isMacOS) {
    return TerminalTargetPlatform.macos;
  }
  if (io.Platform.isLinux) {
    return TerminalTargetPlatform.linux;
  }
  if (io.Platform.isWindows) {
    return TerminalTargetPlatform.windows;
  }
  return TerminalTargetPlatform.unknown;
}

class RuntimeTerminal {
  RuntimeTerminal({
    required this.id,
    required this.name,
    required this.cwd,
    required this.history,
  });

  factory RuntimeTerminal.fromJson(Map<String, dynamic> json) {
    return RuntimeTerminal(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'Terminal'),
      cwd: _string(json['cwd']),
      history: _list(json['history'])
          .map((item) => TerminalEvent.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String id;
  final String name;
  final String cwd;
  final List<TerminalEvent> history;

  RuntimeTerminal withEvent(TerminalEvent event) {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: [...history, event],
    );
  }

  RuntimeTerminal cleared() {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: const [],
    );
  }
}

class TerminalEvent {
  TerminalEvent({
    required this.command,
    required this.output,
    required this.exitCode,
    required this.durationMs,
    required this.error,
  });

  factory TerminalEvent.fromJson(Map<String, dynamic> json) {
    return TerminalEvent(
      command: _string(json['command']),
      output: _string(json['output']),
      exitCode: _int(json['exitCode']),
      durationMs: _int(json['durationMs']),
      error: _string(json['error']),
    );
  }

  final String command;
  final String output;
  final int exitCode;
  final int durationMs;
  final String error;
}

class RuntimeLogSnapshot {
  RuntimeLogSnapshot({
    required this.sources,
    required this.lines,
    required this.error,
  });

  factory RuntimeLogSnapshot.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSnapshot(
      sources: _list(json['sources'])
          .map((item) => RuntimeLogSource.fromJson(_jsonMap(item)))
          .toList(),
      lines: _list(json['lines'])
          .map((item) => RuntimeLogEntry.fromJson(_jsonMap(item)))
          .toList(),
      error: _string(json['error']),
    );
  }

  factory RuntimeLogSnapshot.endpointUnavailable() {
    return RuntimeLogSnapshot(
      sources: const [],
      lines: const [],
      error:
          'Developer log endpoint is not available in the running TasteCode backend.',
    );
  }

  final List<RuntimeLogSource> sources;
  final List<RuntimeLogEntry> lines;
  final String error;
}

class RuntimeLogSource {
  RuntimeLogSource({
    required this.kind,
    required this.path,
    required this.exists,
    required this.size,
    required this.modified,
    required this.error,
  });

  factory RuntimeLogSource.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSource(
      kind: _string(json['kind'], fallback: 'log'),
      path: _string(json['path']),
      exists: _bool(json['exists']),
      size: _int(json['size']),
      modified: _string(json['modified']),
      error: _string(json['error']),
    );
  }

  final String kind;
  final String path;
  final bool exists;
  final int size;
  final String modified;
  final String error;
}

class RuntimeLogEntry {
  RuntimeLogEntry({
    required this.kind,
    required this.source,
    required this.timestamp,
    required this.level,
    required this.message,
    required this.line,
  });

  factory RuntimeLogEntry.fromJson(Map<String, dynamic> json) {
    return RuntimeLogEntry(
      kind: _string(json['kind'], fallback: 'log'),
      source: _string(json['source']),
      timestamp: _string(json['timestamp']),
      level: _string(json['level']),
      message: _string(json['message']),
      line: _string(json['line']),
    );
  }

  final String kind;
  final String source;
  final String timestamp;
  final String level;
  final String message;
  final String line;
}

class RuntimeAsk {
  RuntimeAsk({
    required this.id,
    required this.question,
    required this.options,
    required this.multiple,
  });

  factory RuntimeAsk.fromJson(Map<String, dynamic> json) {
    return RuntimeAsk(
      id: _string(json['id']),
      question: _string(json['question']),
      options: _stringList(json['options']),
      multiple: _bool(json['multiple']),
    );
  }

  final String id;
  final String question;
  final List<String> options;
  final bool multiple;
  bool answered = false;
  String answer = '';
  String? error;
}

class RuntimeContext {
  RuntimeContext({required this.used, required this.max});

  factory RuntimeContext.fromJson(Map<String, dynamic> json) {
    return RuntimeContext(
      used: _int(json['used']),
      max: _int(json['max']),
    );
  }

  final int used;
  final int max;
}

class RuntimeTokenSpeed {
  RuntimeTokenSpeed({
    required this.outputTokens,
    required this.tokensPerSecond,
    required this.promptProcessingMs,
    required this.timeToFirstTokenMs,
    required this.decodeMs,
  });

  factory RuntimeTokenSpeed.fromJson(Map<String, dynamic> json) {
    return RuntimeTokenSpeed(
      outputTokens: _int(json['outputTokens']),
      tokensPerSecond: _double(json['tokensPerSecond']),
      promptProcessingMs: _int(json['promptProcessingMs']),
      timeToFirstTokenMs: _int(json['timeToFirstTokenMs']),
      decodeMs: _int(json['decodeMs']),
    );
  }

  final int outputTokens;
  final double tokensPerSecond;
  final int promptProcessingMs;
  final int timeToFirstTokenMs;
  final int decodeMs;
}

class RuntimeCompaction {
  RuntimeCompaction({required this.afterTokens});

  factory RuntimeCompaction.fromJson(Map<String, dynamic> json) {
    return RuntimeCompaction(afterTokens: _int(json['afterTokens']));
  }

  final int afterTokens;
}

class RuntimeProvider {
  RuntimeProvider({
    required this.model,
    required this.provider,
    required this.contextMax,
  });

  factory RuntimeProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeProvider(
      model: _string(json['model']),
      provider: _string(json['provider']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final int contextMax;
}

class RuntimeSubmitResult {
  RuntimeSubmitResult({
    required this.output,
    required this.tools,
    required this.context,
    required this.provider,
  });

  factory RuntimeSubmitResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSubmitResult(
      output: _string(json['output']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      context: RuntimeContext.fromJson(_jsonMap(json['context'])),
      provider: json['provider'] == null
          ? null
          : RuntimeProvider.fromJson(_jsonMap(json['provider'])),
    );
  }

  final String output;
  final List<RuntimeTool> tools;
  final RuntimeContext context;
  final RuntimeProvider? provider;
}

class RuntimeWorkforce {
  RuntimeWorkforce({
    required this.teams,
    required this.agents,
  });

  factory RuntimeWorkforce.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforce(
      teams: _list(json['teams']),
      agents: _list(json['agents']),
    );
  }

  final List<Object?> teams;
  final List<Object?> agents;
}

String summarizeToolInput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    if (decoded is Map) {
      for (final key in [
        'filePath',
        'file_path',
        'path',
        'absolute_path',
        'targetPath',
        'target_path',
        'file',
        'cmd',
        'command',
        'query',
        'url',
        'pattern'
      ]) {
        final value = decoded[key];
        if (value != null && value.toString().trim().isNotEmpty) {
          return value.toString();
        }
      }
    }
  } catch (_) {}
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  return compact.length > 96 ? '${compact.substring(0, 96)}...' : compact;
}

String projectNameFromPath(String path, {String fallback = 'Project'}) {
  final parts = path.trim().split(RegExp(r'[/\\]+')).where((p) => p.isNotEmpty);
  return parts.isEmpty ? fallback : parts.last;
}

const permissionModeOptions = <String>[
  _permissionModeReadOnly,
  _permissionModeWorkspaceWrite,
  _permissionModeDangerFullAccess,
];

String normalizePermissionMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'readonly':
    case 'read-only':
    case 'read':
    case 'plan':
      return _permissionModeReadOnly;
    case 'workspace-write':
    case 'workspace':
    case 'acceptedits':
    case 'auto':
      return _permissionModeWorkspaceWrite;
    case 'danger-full-access':
    case 'full-access':
    case 'full':
    case 'dontask':
      return _permissionModeDangerFullAccess;
    default:
      return _permissionModeDangerFullAccess;
  }
}

String permissionModeLabel(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return 'Read only';
    case _permissionModeWorkspaceWrite:
      return 'Workspace write';
    case _permissionModeDangerFullAccess:
      return 'Full access';
    default:
      return 'Full access';
  }
}

String permissionModeDescription(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return 'Inspect files and ask before making changes.';
    case _permissionModeWorkspaceWrite:
      return 'Edit files inside the active workspace.';
    case _permissionModeDangerFullAccess:
      return 'Run unrestricted tools after macOS allows disk access.';
    default:
      return 'Run unrestricted tools after macOS allows disk access.';
  }
}

IconData permissionModeIcon(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return Icons.visibility_outlined;
    case _permissionModeWorkspaceWrite:
      return Icons.edit_note_outlined;
    case _permissionModeDangerFullAccess:
      return Icons.security;
    default:
      return Icons.security;
  }
}

Color permissionModeColor(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return _blue;
    case _permissionModeWorkspaceWrite:
      return _green;
    case _permissionModeDangerFullAccess:
      return _yellow;
    default:
      return _yellow;
  }
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

Color logLevelColor(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return _red;
  }
  if (normalized.contains('warn')) {
    return _yellow;
  }
  if (normalized.contains('debug') || normalized.contains('trace')) {
    return _blue;
  }
  return _green;
}

bool isDeveloperLogsEndpointUnavailable(String error) {
  final normalized = error.toLowerCase();
  return normalized.contains('developer log endpoint') ||
      normalized.contains('http 404') ||
      normalized.contains('404 page not found');
}

String compactLogTimestamp(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return value;
  }
  final local = parsed.toLocal();
  return '${local.hour.toString().padLeft(2, '0')}:'
      '${local.minute.toString().padLeft(2, '0')}:'
      '${local.second.toString().padLeft(2, '0')}';
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
}

bool _bool(Object? value) {
  if (value is bool) {
    return value;
  }
  final text = value?.toString().toLowerCase();
  return text == 'true' || text == '1' || text == 'yes';
}
