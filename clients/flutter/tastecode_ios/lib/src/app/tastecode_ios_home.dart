part of '../../main.dart';

class TasteCodeIosHome extends StatefulWidget {
  const TasteCodeIosHome({
    super.key,
    required this.api,
    this.initiallyPaired = false,
  });

  final TasteCodeApi api;
  final bool initiallyPaired;

  @override
  State<TasteCodeIosHome> createState() => _TasteCodeIosHomeState();
}

class _TasteCodeIosHomeState extends State<TasteCodeIosHome> {
  late TasteCodeApi _api;
  late bool _paired;
  RuntimeSession? _session;
  RuntimeWorkspaceList? _workspaces;
  MobilePushStatus? _pushStatus;
  bool _refreshing = false;
  bool _pairing = false;
  bool _sending = false;
  bool _registeringPush = false;
  String _status = 'Pair your Mac runtime';
  String _errorText = '';
  final _pairUrlController =
      TextEditingController(text: _initialPairingUrl(_defaultApiBaseUrl));
  final _pairCodeController = TextEditingController();
  final _composerController = TextEditingController();
  final _chatScrollController = ScrollController();
  final _messages = <ChatMessage>[];
  final _chatHistoryByWorkspace = <String, List<ProjectChatHistoryItem>>{};
  final _chatHistoryLoadingWorkspaces = <String>{};
  final _chatHistoryErrorByWorkspace = <String, String>{};
  final _archivedChatHistoryIds = <String, Set<String>>{};
  final _activeProjectHistoryChatIdByWorkspace = <String, String>{};
  final _standaloneMessages = <ChatMessage>[];
  final _projectMessagesByWorkspace = <String, List<ChatMessage>>{};
  bool _standaloneChatActive = true;
  Timer? _runtimeReconnectTimer;
  Timer? _chatStreamFlushTimer;
  StringBuffer? _pendingAssistantText;
  ChatMessage? _pendingAssistantTextTarget;
  String _activeWorkspacePathOverride = '';
  _IosMobileRightPanelMode _mobileRightPanelMode =
      _IosMobileRightPanelMode.approvals;

  List<RuntimeWorkspaceEntry> get _workspaceEntries {
    final workspaces = _workspaces;
    if (workspaces == null) {
      return const [];
    }
    final entries = <RuntimeWorkspaceEntry>[];
    final seen = <String>{};

    void addWorkspace(RuntimeWorkspaceEntry? workspace) {
      if (workspace == null) {
        return;
      }
      final path = normalizeWorkspacePath(workspace.path);
      if (path.isEmpty || !seen.add(path.toLowerCase())) {
        return;
      }
      entries.add(
        RuntimeWorkspaceEntry(
          name: workspace.name.trim().isEmpty
              ? projectNameFromPath(path, fallback: 'Project')
              : workspace.name.trim(),
          path: path,
        ),
      );
    }

    addWorkspace(workspaces.workspace);
    for (final workspace in workspaces.workspaces) {
      addWorkspace(workspace);
    }
    return List.unmodifiable(entries);
  }

  RuntimeWorkspaceEntry? get _activeWorkspace {
    final entries = _workspaceEntries;
    if (entries.isEmpty) {
      return null;
    }
    final selectedPath = normalizeWorkspacePath(_activeWorkspacePathOverride);
    if (selectedPath.isNotEmpty) {
      for (final workspace in entries) {
        if (sameWorkspacePath(workspace.path, selectedPath)) {
          return workspace;
        }
      }
    }
    final runtimeWorkspace = _workspaces?.workspace;
    if (runtimeWorkspace != null) {
      for (final workspace in entries) {
        if (sameWorkspacePath(workspace.path, runtimeWorkspace.path)) {
          return workspace;
        }
      }
    }
    return entries.first;
  }

  String get _activeMobileChatWorkspacePath {
    if (_standaloneChatActive) {
      return '';
    }
    return normalizeWorkspacePath(_activeWorkspace?.path ?? '');
  }

  void _saveActiveMobileMessages() {
    if (_standaloneChatActive) {
      _standaloneMessages
        ..clear()
        ..addAll(_messages);
      return;
    }
    final path = normalizeWorkspacePath(_activeWorkspace?.path ?? '');
    if (path.isEmpty) {
      return;
    }
    _projectMessagesByWorkspace[path] = List<ChatMessage>.of(_messages);
  }

  void _restoreMobileMessages(Iterable<ChatMessage> messages) {
    _messages
      ..clear()
      ..addAll(messages);
  }

  String _mobileNewChatSubtitle() {
    if (_standaloneChatActive) {
      return 'Standalone conversation';
    }
    return _activeWorkspace?.name ?? 'Project conversation';
  }

  @override
  void initState() {
    super.initState();
    _api = widget.api;
    _paired = widget.initiallyPaired || widget.api.pairingToken.isNotEmpty;
    _pairUrlController.text = _initialPairingUrl(widget.api.baseUrl);
    if (_paired) {
      _status = 'Checking runtime';
      unawaited(_refreshRuntime());
    }
  }

  @override
  void dispose() {
    _pairUrlController.dispose();
    _pairCodeController.dispose();
    _composerController.dispose();
    _chatScrollController.dispose();
    _runtimeReconnectTimer?.cancel();
    _chatStreamFlushTimer?.cancel();
    super.dispose();
  }

  Future<void> _refreshRuntime() async {
    if (!_paired || _refreshing) {
      return;
    }
    setState(() {
      _refreshing = true;
      _errorText = '';
      _status = 'Refreshing runtime';
    });
    try {
      final session = await _api.fetchSession();
      RuntimeWorkspaceList? workspaces;
      MobilePushStatus? pushStatus;
      try {
        workspaces = await _api.fetchWorkspaces();
      } catch (_) {
        workspaces = null;
      }
      try {
        pushStatus = await _api.fetchMobilePushStatus();
      } catch (_) {
        pushStatus = null;
      }
      if (!mounted) {
        return;
      }
      setState(() {
        _session = session;
        _workspaces = workspaces;
        _pushStatus = pushStatus;
        final selectedPath = normalizeWorkspacePath(
          _activeWorkspacePathOverride,
        );
        if (selectedPath.isNotEmpty &&
            _workspaceEntries.every(
              (workspace) => !sameWorkspacePath(workspace.path, selectedPath),
            )) {
          _activeWorkspacePathOverride = '';
        }
        _status = 'Runtime online';
      });
      unawaited(_refreshMobileProjectHistories());
      _runtimeReconnectTimer?.cancel();
      _runtimeReconnectTimer = null;
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Runtime offline';
        _errorText = _friendlyError(error);
      });
      _scheduleRuntimeReconnect();
    } finally {
      if (mounted) {
        setState(() {
          _refreshing = false;
        });
      }
    }
  }

  String _extractPairingCode(String value) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    final uri = Uri.tryParse(trimmed);
    final queryCode = uri?.queryParameters['code'] ??
        uri?.queryParameters['pairing_code'] ??
        uri?.queryParameters['pairCode'];
    if (queryCode != null && queryCode.trim().isNotEmpty) {
      return _extractPairingCode(queryCode);
    }
    final labeledMatch = RegExp(
      r'\b(?:pair(?:ing)?\s*code|code)\b\s*[:#-]?\s*([A-Za-z0-9][A-Za-z0-9\s-]{3,})',
      caseSensitive: false,
    ).firstMatch(trimmed);
    final source = labeledMatch?.group(1) ?? trimmed;
    final compact = source.replaceAll(RegExp(r'[^A-Za-z0-9]'), '');
    return compact;
  }

  Future<void> _pastePairingCodeFromClipboard() async {
    final data = await Clipboard.getData(Clipboard.kTextPlain);
    final code = _extractPairingCode(data?.text ?? '');
    if (!mounted) {
      return;
    }
    if (code.isEmpty) {
      setState(() {
        _errorText = 'Clipboard does not contain a pairing code.';
      });
      return;
    }
    setState(() {
      _pairCodeController.value = TextEditingValue(
        text: code,
        selection: TextSelection.collapsed(offset: code.length),
      );
      _errorText = '';
    });
  }

  Future<void> _pairRuntime() async {
    final baseUrl = _pairUrlController.text.trim();
    final code = _extractPairingCode(_pairCodeController.text);
    if (baseUrl.isEmpty || baseUrl == _runtimeUrlPlaceholder || code.isEmpty) {
      setState(() {
        _errorText = 'Enter a valid runtime URL and pairing code.';
      });
      return;
    }
    setState(() {
      _pairing = true;
      _errorText = '';
      _status = 'Pairing runtime';
    });
    final pairingApi = TasteCodeApi(baseUrl: baseUrl);
    try {
      final verified = await pairingApi.verifyPairing(code);
      final pairedUrl = preferredMobileRuntimeUrl(verified, fallback: baseUrl);
      await IosPairingStore().save(
        baseUrl: pairedUrl,
        token: verified.token,
      );
      final pairedApi = TasteCodeApi(
        baseUrl: pairedUrl,
        pairingToken: verified.token,
      );
      if (!mounted) {
        pairedApi.dispose();
        return;
      }
      setState(() {
        _api.dispose();
        _api = pairedApi;
        _paired = true;
        _pairUrlController.text = pairedUrl;
        _pairCodeController.clear();
        _activeWorkspacePathOverride = '';
        _standaloneChatActive = true;
        _standaloneMessages.clear();
        _projectMessagesByWorkspace.clear();
        _archivedChatHistoryIds.clear();
        _activeProjectHistoryChatIdByWorkspace.clear();
        _status = 'Runtime paired';
        _messages.clear();
      });
      _scheduleChatScrollToBottom();
      await _refreshRuntime();
      unawaited(_registerPush());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Pairing failed';
        _errorText = _friendlyError(error);
      });
    } finally {
      pairingApi.dispose();
      if (mounted) {
        setState(() {
          _pairing = false;
        });
      }
    }
  }

  Future<void> _forgetRuntime() async {
    await IosPairingStore().clear();
    final nextApi = TasteCodeApi(baseUrl: _defaultApiBaseUrl);
    setState(() {
      _api.dispose();
      _api = nextApi;
      _paired = false;
      _session = null;
      _workspaces = null;
      _pushStatus = null;
      _messages.clear();
      _standaloneMessages.clear();
      _projectMessagesByWorkspace.clear();
      _standaloneChatActive = true;
      _chatHistoryByWorkspace.clear();
      _chatHistoryLoadingWorkspaces.clear();
      _chatHistoryErrorByWorkspace.clear();
      _archivedChatHistoryIds.clear();
      _activeProjectHistoryChatIdByWorkspace.clear();
      _activeWorkspacePathOverride = '';
      _status = 'Pair your Mac runtime';
      _errorText = '';
      _pairUrlController.text = _initialPairingUrl(_defaultApiBaseUrl);
      _runtimeReconnectTimer?.cancel();
      _runtimeReconnectTimer = null;
    });
  }

  void _scheduleRuntimeReconnect() {
    if (!_paired || _runtimeReconnectTimer != null) {
      return;
    }
    _runtimeReconnectTimer = Timer(const Duration(seconds: 5), () {
      _runtimeReconnectTimer = null;
      if (!mounted || !_paired || _refreshing) {
        return;
      }
      unawaited(_refreshRuntime());
    });
  }

  Future<void> _registerPush() async {
    if (!_paired || _registeringPush) {
      return;
    }
    setState(() {
      _registeringPush = true;
    });
    try {
      final token = await IosPushBridge().requestDeviceToken();
      if (token.trim().isEmpty) {
        if (mounted) {
          setState(() {
            _errorText = 'Push permission was not granted.';
          });
        }
        return;
      }
      final status = await _api.registerMobilePushDevice(
        MobilePushRegistration(deviceToken: token),
      );
      if (mounted) {
        setState(() {
          _pushStatus = status;
          _status = status.registered
              ? 'Push notifications enabled'
              : 'Push notifications pending';
        });
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          _errorText = _friendlyError(error);
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _registeringPush = false;
        });
      }
    }
  }

  Future<void> _sendPrompt() async {
    final input = _composerController.text.trim();
    if (input.isEmpty || _sending) {
      return;
    }
    if (!_paired) {
      setState(() {
        _errorText = 'Pair a Mac runtime before starting a chat.';
      });
      return;
    }
    final workspaceRoot = _activeMobileChatWorkspacePath;
    _composerController.clear();
    final assistant = ChatMessage.assistant('', turnDone: false);
    setState(() {
      _sending = true;
      _errorText = '';
      _status = 'Streaming response';
      _messages
        ..add(ChatMessage.user(input))
        ..add(assistant);
      _saveActiveMobileMessages();
    });
    _scheduleChatScrollToBottom();
    try {
      await for (final event in _api.streamTurn(
        input,
        workspaceRoot: workspaceRoot.isEmpty ? null : workspaceRoot,
      )) {
        if (!mounted) {
          return;
        }
        if (event.type == 'text') {
          _queueAssistantText(assistant, event.text);
          continue;
        }
        _flushPendingAssistantText();
        if (!mounted) {
          return;
        }
        setState(() {
          switch (event.type) {
            case 'tool':
              final tool = event.tool;
              if (tool != null) {
                assistant.upsertTool(tool);
              }
              break;
            case 'ask':
              final ask = event.ask;
              if (ask != null) {
                assistant.appendAsk(ask);
              }
              break;
            case 'done':
              final output = event.result?.output.trim() ?? '';
              if (assistant.text.trim().isEmpty && output.isNotEmpty) {
                assistant.setText(output);
              }
              assistant.turnSummary = event.result?.turnSummary;
              assistant.markTurnDone();
              break;
          }
        });
        _scheduleChatScrollToBottom();
      }
      if (mounted) {
        _flushPendingAssistantText();
        setState(() {
          assistant.markTurnDone();
          _status = 'Ready';
        });
        _scheduleChatScrollToBottom();
        unawaited(_refreshRuntime());
      }
    } catch (error) {
      if (mounted) {
        _flushPendingAssistantText();
        setState(() {
          assistant.markTurnDone();
          assistant.text = assistant.text.trim().isEmpty
              ? 'Request failed: ${_friendlyError(error)}'
              : assistant.text;
          _status = 'Request failed';
          _errorText = _friendlyError(error);
        });
        _scheduleChatScrollToBottom();
      }
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
        });
      }
    }
  }

  void _queueAssistantText(ChatMessage assistant, String text) {
    if (text.isEmpty) {
      return;
    }
    _pendingAssistantTextTarget = assistant;
    (_pendingAssistantText ??= StringBuffer()).write(text);
    _chatStreamFlushTimer ??= Timer(
      const Duration(milliseconds: 64),
      _flushPendingAssistantText,
    );
  }

  void _flushPendingAssistantText() {
    final target = _pendingAssistantTextTarget;
    final text = _pendingAssistantText?.toString() ?? '';
    _chatStreamFlushTimer?.cancel();
    _chatStreamFlushTimer = null;
    _pendingAssistantText = null;
    _pendingAssistantTextTarget = null;
    if (!mounted || target == null || text.isEmpty) {
      return;
    }
    setState(() {
      target.appendText(text);
    });
    _scheduleChatScrollToBottom();
  }

  void _scheduleChatScrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_chatScrollController.hasClients) {
        return;
      }
      _chatScrollController.animateTo(
        _chatScrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
      );
    });
  }

  void _stopActiveTurn() {
    setState(() {
      _sending = false;
      _status = 'Stopped';
      for (final message in _messages.reversed) {
        if (message.role == MessageRole.assistant && !message.turnDone) {
          message.markTurnDone();
          break;
        }
      }
    });
  }

  void _startNewMobileChat() {
    setState(() {
      _messages.clear();
      if (_standaloneChatActive) {
        _standaloneMessages.clear();
      } else {
        final path = normalizeWorkspacePath(_activeWorkspace?.path ?? '');
        if (path.isNotEmpty) {
          _projectMessagesByWorkspace.remove(path);
          _activeProjectHistoryChatIdByWorkspace.remove(path);
        }
      }
      _composerController.clear();
      _errorText = '';
      _status =
          _paired ? 'New ${_mobileNewChatSubtitle()}' : 'Pair your Mac runtime';
    });
    _scheduleChatScrollToBottom();
  }

  void _selectStandaloneMobileChat() {
    setState(() {
      _saveActiveMobileMessages();
      _standaloneChatActive = true;
      _activeWorkspacePathOverride = '';
      _restoreMobileMessages(_standaloneMessages);
      _composerController.clear();
      _errorText = '';
      _status = 'Standalone chat';
    });
    _scheduleChatScrollToBottom();
  }

  Future<void> _refreshMobileProjectHistories() async {
    if (!_paired) {
      return;
    }
    final workspaces = _workspaceEntries;
    for (final workspace in workspaces) {
      unawaited(_loadMobileProjectHistory(workspace.path));
    }
  }

  Set<String> _archivedMobileChatHistoryIdsForWorkspace(String workspacePath) {
    return _archivedChatHistoryIds[normalizeWorkspacePath(workspacePath)] ??
        const <String>{};
  }

  void _markMobileChatHistoryArchived(
    String workspacePath,
    Iterable<String> ids,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final archived = _archivedChatHistoryIds.putIfAbsent(
      workspace,
      () => <String>{},
    );
    for (final id in ids) {
      final trimmed = id.trim();
      if (trimmed.isNotEmpty) {
        archived.add(trimmed);
      }
    }
  }

  List<ProjectChatHistoryItem> _visibleMobileProjectHistory(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    return filterArchivedChatHistory(
      history,
      _archivedMobileChatHistoryIdsForWorkspace(workspacePath),
    );
  }

  Future<void> _loadMobileProjectHistory(String workspacePath) async {
    final path = normalizeWorkspacePath(workspacePath);
    if (path.isEmpty ||
        !_paired ||
        _chatHistoryLoadingWorkspaces.contains(path)) {
      return;
    }
    if (mounted) {
      setState(() {
        _chatHistoryLoadingWorkspaces.add(path);
        _chatHistoryErrorByWorkspace.remove(path);
      });
    }
    try {
      final history = await _api.fetchProjectChatHistory(cwd: path);
      if (!mounted) {
        return;
      }
      setState(() {
        _chatHistoryByWorkspace[path] =
            _visibleMobileProjectHistory(path, history);
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _chatHistoryErrorByWorkspace[path] = _friendlyError(error);
      });
    } finally {
      if (mounted) {
        setState(() {
          _chatHistoryLoadingWorkspaces.remove(path);
        });
      }
    }
  }

  Future<void> _openMobileProjectHistory(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  ) async {
    final path = normalizeWorkspacePath(workspace.path);
    if (path.isEmpty || item.chatId.trim().isEmpty) {
      return;
    }
    setState(() {
      _saveActiveMobileMessages();
      _standaloneChatActive = false;
      _activeWorkspacePathOverride = path;
      _activeProjectHistoryChatIdByWorkspace[path] = item.chatId.trim();
      _status = 'Loading chat history';
      _errorText = '';
    });
    try {
      final conversation = await _api.fetchProjectChatConversation(
        item.chatId,
        cwd: path,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _messages
          ..clear()
          ..addAll(
            conversation.messages.map((message) => message.toChatMessage()),
          );
        _composerController.clear();
        _status = 'Loaded ${conversation.title}';
      });
      _scheduleChatScrollToBottom();
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'History failed';
        _errorText = _friendlyError(error);
      });
    }
  }

  Future<void> _archiveMobileProjectHistory(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  ) async {
    final path = normalizeWorkspacePath(workspace.path);
    final chatId = item.chatId.trim();
    if (path.isEmpty || chatId.isEmpty) {
      return;
    }
    if (item.running) {
      setState(() {
        _status = 'Chat is running';
      });
      return;
    }
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: _surface,
        title: const Text('Archive chat?', style: TextStyle(color: _text)),
        content: Text(
          'Hide "${item.title}" from this project chat history and keep it in archive storage.',
          style: const TextStyle(color: _muted),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Archive'),
          ),
        ],
      ),
    );
    if (confirmed != true) {
      return;
    }
    final archivedActiveChat = !_standaloneChatActive &&
        sameWorkspacePath(_activeMobileChatWorkspacePath, path) &&
        _activeProjectHistoryChatIdByWorkspace[path] == chatId;
    setState(() {
      _status = 'Archiving chat';
      _errorText = '';
    });
    try {
      await _api.archiveProjectChatHistory(chatId, cwd: path);
      if (!mounted) {
        return;
      }
      _finishMobileProjectHistoryArchive(
        workspacePath: path,
        chatId: chatId,
        archivedActiveChat: archivedActiveChat,
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Archive chat failed';
        _errorText = _friendlyError(error);
      });
    }
  }

  void _finishMobileProjectHistoryArchive({
    required String workspacePath,
    required String chatId,
    required bool archivedActiveChat,
  }) {
    final path = normalizeWorkspacePath(workspacePath);
    final trimmedChatId = chatId.trim();
    if (path.isEmpty || trimmedChatId.isEmpty) {
      return;
    }
    setState(() {
      _markMobileChatHistoryArchived(path, [trimmedChatId]);
      final current = _chatHistoryByWorkspace[path] ?? const [];
      _chatHistoryByWorkspace[path] =
          current.where((item) => item.chatId.trim() != trimmedChatId).toList();
      if (archivedActiveChat) {
        _standaloneChatActive = false;
        _activeWorkspacePathOverride = path;
        _activeProjectHistoryChatIdByWorkspace.remove(path);
        _projectMessagesByWorkspace.remove(path);
        _messages.clear();
        _composerController.clear();
      }
      _status = 'Chat archived';
      _errorText = '';
    });
    _scheduleChatScrollToBottom();
  }

  void _selectMobileWorkspace(RuntimeWorkspaceEntry workspace) {
    final path = normalizeWorkspacePath(workspace.path);
    if (path.isEmpty) {
      return;
    }
    setState(() {
      _saveActiveMobileMessages();
      _standaloneChatActive = false;
      _activeWorkspacePathOverride = path;
      _restoreMobileMessages(_projectMessagesByWorkspace[path] ?? const []);
      _activeProjectHistoryChatIdByWorkspace.remove(path);
      _composerController.clear();
      _errorText = '';
      _status =
          'Using ${workspace.name.trim().isEmpty ? projectNameFromPath(path, fallback: 'Project') : workspace.name.trim()}';
    });
    _scheduleChatScrollToBottom();
  }

  void _copyChatTarget(String value) {
    final text = value.trim();
    if (text.isEmpty || !mounted) {
      return;
    }
    unawaited(Clipboard.setData(ClipboardData(text: text)));
    showTasteCodeToast(context, 'Copied');
  }

  Future<void> _copyChatArtifactPath(
    String path,
    ArtifactOpenAction action,
  ) async {
    final text = path.trim();
    if (text.isEmpty) {
      return;
    }
    await Clipboard.setData(ClipboardData(text: text));
    if (mounted) {
      showTasteCodeToast(context, 'Artifact path copied');
    }
  }

  void _setComposerPrompt(String prompt) {
    _composerController.text = prompt;
    _composerController.selection = TextSelection.collapsed(
      offset: _composerController.text.length,
    );
  }

  void _setMobileRightPanelMode(_IosMobileRightPanelMode mode) {
    if (_mobileRightPanelMode == mode) {
      return;
    }
    setState(() {
      _mobileRightPanelMode = mode;
    });
  }

  Future<void> _answerAsk(RuntimeAsk ask, String answer) async {
    if (ask.answered) {
      return;
    }
    setState(() {
      ask.answered = true;
      ask.answer = answer;
      ask.error = null;
    });
    try {
      await _api.answerAsk(ask.id, answer);
      if (mounted) {
        setState(() {
          _status = 'Approval sent';
        });
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          ask.answered = false;
          ask.error = _friendlyError(error);
          _errorText = ask.error ?? '';
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!_paired) {
      return Scaffold(
        body: SafeArea(child: _buildPairingPage()),
      );
    }
    return Scaffold(
      body: SafeArea(
        child: _buildChatsPage(),
      ),
    );
  }

  String _friendlyError(Object error) {
    if (error is TasteCodeApiException) {
      return error.userMessage;
    }
    return error.toString();
  }
}
