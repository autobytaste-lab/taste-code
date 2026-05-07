import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:desktop_drop/desktop_drop.dart';
import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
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
const _toolRunningText = Color(0xff6f7787);
const _toolDoneText = Color(0xff6f7787);
const _softGrey = Color(0xff242b3a);
const _softBlue = Color(0x187dd3fc);
const _green = Color(0xff83d982);
const _red = Color(0xffff6b8a);
const _yellow = Color(0xfff0d35a);
const _terminalBackground = Color(0xff0b0e14);
const _terminalText = Color(0xffd9e2f2);
const _terminalPaneBackground = Color(0xf2080b10);
const _terminalAccent = Color(0xff78e4c4);
const _assistantBodyFontSize = 14.0;
const _toolCallFontSize = _assistantBodyFontSize;
const _minLeftSidebarWidth = 220.0;
const _defaultLeftSidebarWidth = 292.0;
const _maxLeftSidebarWidth = 520.0;
const _minRightPanelWidth = 360.0;
const _defaultRightPanelWidth = 560.0;
const _maxRightPanelWidth = 820.0;
const _minTerminalPanelHeight = 240.0;
const _defaultTerminalPanelHeight = 360.0;
const _reviewDiffFontSize = 12.0;
const _reviewDiffLineHeight = 1.32;
const _permissionModeReadOnly = 'read-only';
const _permissionModeWorkspaceWrite = 'workspace-write';
const _permissionModeDangerFullAccess = 'danger-full-access';

enum TasteCodeUIMode {
  defaultMode,
  gsd,
}

enum GsdProductBuilderMode {
  home,
  newProduct,
  improveProject,
  copyWebsite,
  progress,
  advanced,
}

enum GsdBuildDepth {
  prototype,
  mvp,
  businessReady,
}

enum GsdProductType {
  appWebsite,
  automationTool,
  aiAssistant,
  dashboardAdmin,
  mobileDesktop,
  notSure,
}

enum GsdCopyFidelity {
  close,
  asSimilarAsPossible,
  adaptToProject,
}

class GsdRoadmapStep {
  const GsdRoadmapStep({
    required this.number,
    required this.title,
    required this.description,
    required this.status,
  });

  final int number;
  final String title;
  final String description;
  final GsdStepStatus status;
}

enum GsdStepStatus {
  notStarted,
  ready,
  inProgress,
  done,
  blocked,
  failed,
  skipped,
}

class GsdPlanningFileStatus {
  const GsdPlanningFileStatus({
    required this.name,
    required this.path,
    required this.exists,
  });

  final String name;
  final String path;
  final bool exists;
}

String tasteCodeUIModeLabel(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.gsd:
      return 'GSD';
    case TasteCodeUIMode.defaultMode:
      return 'Default';
  }
}

String tasteCodeUIModeTooltip(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.gsd:
      return 'Switch to default chat mode';
    case TasteCodeUIMode.defaultMode:
      return 'Switch to GSD Product Builder mode';
  }
}

TasteCodeUIMode toggledTasteCodeUIMode(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.gsd:
      return TasteCodeUIMode.defaultMode;
    case TasteCodeUIMode.defaultMode:
      return TasteCodeUIMode.gsd;
  }
}

String gsdProductBuilderPrompt(String action) {
  switch (action) {
    case 'new':
      return gsdNewProductPrompt('Build a macOS app for ');
    case 'improve':
      return '/gsd explore';
    case 'website':
      return gsdCopyWebsitePrompt(
        url: 'https://example.com',
        feature: 'pricing page',
        fidelity: GsdCopyFidelity.asSimilarAsPossible,
      );
    case 'progress':
      return '/gsd status';
    case 'roadmap':
      return '/gsd roadmap_analyze';
    case 'build':
      return '/automation';
    case 'continue':
      return '/automation continue';
    case 'phase':
      return '/gsd begin 1';
    case 'complete':
      return '/gsd complete 1';
    default:
      return '/gsd ';
  }
}

String gsdNewProductPrompt(String brief) {
  final sanitized = gsdEscapeQuotedArgument(brief.trim());
  return '/gsd new auto=true "$sanitized"';
}

String gsdNewProductCommand({
  required String idea,
  required GsdProductType productType,
  required GsdBuildDepth depth,
  String workspacePath = '',
}) {
  final trimmedIdea = idea.trim().isEmpty
      ? 'Build a useful product from this workspace'
      : idea.trim();
  final workspace = workspacePath.trim();
  final brief = [
    trimmedIdea,
    'Product type: ${gsdProductTypeLabel(productType)}.',
    'Build depth: ${gsdBuildDepthLabel(depth)}.',
    gsdBuildDepthDescription(depth),
    if (workspace.isNotEmpty) ...[
      'Workspace root: $workspace.',
      'Use absolute paths under this workspace root for file and directory operations.',
    ],
  ].join(' ');
  return gsdNewProductPrompt(brief);
}

String gsdCopyWebsitePrompt({
  required String url,
  required String feature,
  required GsdCopyFidelity fidelity,
}) {
  final normalizedUrl = url.trim().isEmpty ? 'https://example.com' : url.trim();
  final normalizedFeature =
      feature.trim().isEmpty ? 'homepage flow' : feature.trim();
  final quotedFeature = gsdEscapeQuotedArgument(normalizedFeature);
  final quotedFidelity =
      gsdEscapeQuotedArgument(gsdCopyFidelityLabel(fidelity));
  return '/gsd copy $normalizedUrl "$quotedFeature" fidelity="$quotedFidelity"';
}

String gsdEscapeQuotedArgument(String value) {
  return value.replaceAll('\\', '\\\\').replaceAll('"', '\\"');
}

String gsdProductTypeLabel(GsdProductType type) {
  switch (type) {
    case GsdProductType.appWebsite:
      return 'App or website';
    case GsdProductType.automationTool:
      return 'Automation tool';
    case GsdProductType.aiAssistant:
      return 'AI assistant';
    case GsdProductType.dashboardAdmin:
      return 'Dashboard or admin panel';
    case GsdProductType.mobileDesktop:
      return 'Mobile or desktop app';
    case GsdProductType.notSure:
      return 'Not sure';
  }
}

IconData gsdProductTypeIcon(GsdProductType type) {
  switch (type) {
    case GsdProductType.appWebsite:
      return Icons.web_asset_outlined;
    case GsdProductType.automationTool:
      return Icons.settings_suggest_outlined;
    case GsdProductType.aiAssistant:
      return Icons.auto_awesome_outlined;
    case GsdProductType.dashboardAdmin:
      return Icons.dashboard_customize_outlined;
    case GsdProductType.mobileDesktop:
      return Icons.devices_outlined;
    case GsdProductType.notSure:
      return Icons.help_outline;
  }
}

String gsdBuildDepthLabel(GsdBuildDepth depth) {
  switch (depth) {
    case GsdBuildDepth.prototype:
      return 'Fast Prototype';
    case GsdBuildDepth.mvp:
      return 'Polished MVP';
    case GsdBuildDepth.businessReady:
      return 'Business Ready';
  }
}

String gsdBuildDepthDescription(GsdBuildDepth depth) {
  switch (depth) {
    case GsdBuildDepth.prototype:
      return 'Smallest useful version with the core workflow working.';
    case GsdBuildDepth.mvp:
      return 'Includes design polish, onboarding, tests, and docs.';
    case GsdBuildDepth.businessReady:
      return 'Includes production details such as auth, analytics, deployment, and reliability.';
  }
}

String gsdCopyFidelityLabel(GsdCopyFidelity fidelity) {
  switch (fidelity) {
    case GsdCopyFidelity.close:
      return 'close match';
    case GsdCopyFidelity.asSimilarAsPossible:
      return 'as similar as possible';
    case GsdCopyFidelity.adaptToProject:
      return 'adapt to current project';
  }
}

String gsdStepStatusLabel(GsdStepStatus status) {
  switch (status) {
    case GsdStepStatus.notStarted:
      return 'Not started';
    case GsdStepStatus.ready:
      return 'Ready';
    case GsdStepStatus.inProgress:
      return 'In progress';
    case GsdStepStatus.done:
      return 'Done';
    case GsdStepStatus.blocked:
      return 'Needs attention';
    case GsdStepStatus.failed:
      return 'Failed';
    case GsdStepStatus.skipped:
      return 'Skipped';
  }
}

List<GsdRoadmapStep> defaultGsdRoadmapPreviewSteps() {
  return const [
    GsdRoadmapStep(
      number: 1,
      title: 'Create product plan',
      description: 'Write product summary, requirements, and use cases.',
      status: GsdStepStatus.ready,
    ),
    GsdRoadmapStep(
      number: 2,
      title: 'Review roadmap',
      description: 'Turn the plan into clear implementation phases.',
      status: GsdStepStatus.notStarted,
    ),
    GsdRoadmapStep(
      number: 3,
      title: 'Start build session',
      description: 'Run autonomous implementation for the next phase.',
      status: GsdStepStatus.notStarted,
    ),
    GsdRoadmapStep(
      number: 4,
      title: 'Review and ship',
      description: 'Inspect changed files, run checks, and complete the phase.',
      status: GsdStepStatus.notStarted,
    ),
  ];
}

List<String> gsdProductBuilderPresetBriefs() {
  return const [
    'Build a macOS app for indie developers to plan, run, and review autonomous coding phases',
    'Build a dashboard for product teams to turn ideas into requirements, roadmap phases, and release notes',
    'Build a client portal for agencies to collect project briefs, approve milestones, and review shipped work',
  ];
}

List<GsdPlanningFileStatus> gsdPlanningFileStatuses(FileEntry? root) {
  const files = [
    ('PROJECT.md', '.planning/PROJECT.md'),
    ('REQUIREMENTS.md', '.planning/REQUIREMENTS.md'),
    ('USE_CASES.md', '.planning/USE_CASES.md'),
    ('ROADMAP.md', '.planning/ROADMAP.md'),
    ('STATE.md', '.planning/STATE.md'),
  ];
  return [
    for (final file in files)
      GsdPlanningFileStatus(
        name: file.$1,
        path: file.$2,
        exists: root == null ? false : fileEntryContainsPath(root, file.$2),
      ),
  ];
}

bool fileEntryContainsPath(FileEntry root, String relativePath) {
  final normalized = relativePath
      .replaceAll('\\', '/')
      .split('/')
      .where((part) => part.trim().isNotEmpty)
      .toList();
  if (normalized.isEmpty) {
    return false;
  }
  return _fileEntryContainsPathParts(root, normalized, 0);
}

bool _fileEntryContainsPathParts(
  FileEntry entry,
  List<String> parts,
  int index,
) {
  if (index >= parts.length) {
    return true;
  }
  for (final child in entry.children) {
    if (child.name == parts[index]) {
      return _fileEntryContainsPathParts(child, parts, index + 1);
    }
  }
  return false;
}

const _tasteCodeTerminalTheme = TerminalTheme(
  cursor: _terminalAccent,
  selection: Color(0x6678e4c4),
  foreground: _terminalText,
  background: _terminalPaneBackground,
  black: Color(0xff000000),
  red: Color(0xffff6b8a),
  green: _terminalAccent,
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
        textTheme: _tasteCodeTextTheme(ThemeData.dark().textTheme),
        textButtonTheme: TextButtonThemeData(
          style: TextButton.styleFrom(
            textStyle: const TextStyle(fontWeight: FontWeight.w400),
          ),
        ),
        filledButtonTheme: FilledButtonThemeData(
          style: FilledButton.styleFrom(
            textStyle: const TextStyle(fontWeight: FontWeight.w400),
          ),
        ),
        outlinedButtonTheme: OutlinedButtonThemeData(
          style: OutlinedButton.styleFrom(
            textStyle: const TextStyle(fontWeight: FontWeight.w400),
          ),
        ),
      ),
      home: TasteCodeHome(api: api),
    );
  }
}

TextTheme _tasteCodeTextTheme(TextTheme base) {
  final colored = base.apply(bodyColor: _text, displayColor: _text);
  TextStyle? regular(TextStyle? style, double size) {
    return style?.copyWith(fontWeight: FontWeight.w400, fontSize: size);
  }

  return colored.copyWith(
    displayLarge: regular(colored.displayLarge, 14),
    displayMedium: regular(colored.displayMedium, 14),
    displaySmall: regular(colored.displaySmall, 14),
    headlineLarge: regular(colored.headlineLarge, 14),
    headlineMedium: regular(colored.headlineMedium, 14),
    headlineSmall: regular(colored.headlineSmall, 14),
    titleLarge: regular(colored.titleLarge, 14),
    titleMedium: regular(colored.titleMedium, 13),
    titleSmall: regular(colored.titleSmall, 12),
    bodyLarge: regular(colored.bodyLarge, 14),
    bodyMedium: regular(colored.bodyMedium, 13),
    bodySmall: regular(colored.bodySmall, 12),
    labelLarge: regular(colored.labelLarge, 12),
    labelMedium: regular(colored.labelMedium, 12),
    labelSmall: regular(colored.labelSmall, 11),
  );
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
  RuntimeGitStatus? _gitStatus;
  List<ProjectChatHistoryItem> _chatHistory = const [];
  List<RuntimeProviderChoice> _providerChoices = const [];
  List<String> _modelChoices = const [];
  List<TodoListItem> _workspaceTodos = const [];
  List<SidebarProject> _extraProjects = const [];
  List<ChatAttachment> _pendingAttachments = const [];
  final _embeddedTerminals = <EmbeddedTerminalSession>[];
  List<RuntimeLogEntry> _developerLogs = const [];
  List<RuntimeLogSource> _developerLogSources = const [];
  final _archivedChatHistoryIds = <String, Set<String>>{};
  String _activeChatId = '';
  String _activeWorkspacePath = '';
  String? _activeEmbeddedTerminalId;
  int _nextChatId = 1;
  int _nextQueuedInputId = 1;
  int _nextEmbeddedTerminalId = 1;
  bool _leftSidebarVisible = true;
  bool _rightPanelVisible = true;
  bool _terminalVisible = false;
  bool _developerLogsVisible = false;
  bool _developerLogsLoading = false;
  bool _providerLoading = false;
  bool _modelLoading = false;
  bool _projectHistoryExpanded = true;
  bool _attachmentDropActive = false;
  double _leftSidebarWidth = _defaultLeftSidebarWidth;
  double _rightPanelWidth = _defaultRightPanelWidth;
  double _terminalPanelHeight = _defaultTerminalPanelHeight;
  String _sidebarSearch = '';
  String _developerLogsError = '';
  String _providerError = '';
  String _modelError = '';
  String _selectedArtifactPath = '';
  Timer? _developerLogsTimer;
  Timer? _turnElapsedTimer;
  Timer? _streamTextFlushTimer;
  final _pendingAssistantText = <String, StringBuffer>{};
  io.Directory? _uploadRoot;
  bool _scrollToBottomScheduled = false;
  ReviewPanelMode _reviewMode = ReviewPanelMode.todos;
  TasteCodeUIMode _uiMode = TasteCodeUIMode.defaultMode;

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
      if (chat.id == _activeChatId && _chatBelongsToActiveWorkspace(chat)) {
        return chat;
      }
    }
    for (final chat in _chats) {
      if (_chatBelongsToActiveWorkspace(chat)) {
        _activeChatId = chat.id;
        return chat;
      }
    }
    return _createLocalChat(activate: true);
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

  ChatConversation _createLocalChat({required bool activate}) {
    final workspacePath = _workspacePath;
    final reusable = findReusableEmptyChatForWorkspace(_chats, workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      if (activate || _activeChatId.isEmpty) {
        _activeChatId = reusable.id;
      }
      return reusable;
    }
    final chat = ChatConversation(
      id: newLocalChatId(_nextChatId++),
      title: 'New chat',
      workspacePath: workspacePath,
      context: freshChatRuntimeContext(_session),
    );
    _chats.insert(0, chat);
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
    }
    return chat;
  }

  void _removeDuplicateEmptyChats(ChatConversation keep) {
    _chats.removeWhere((chat) {
      return chat.id != keep.id &&
          chat.isReusableEmptyChat &&
          sameWorkspacePath(chat.workspacePath, keep.workspacePath);
    });
  }

  bool _chatBelongsToActiveWorkspace(ChatConversation chat) {
    return sameWorkspacePath(chat.workspacePath, _workspacePath);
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
    _streamTextFlushTimer?.cancel();
    for (final terminal in _embeddedTerminals) {
      terminal.dispose();
    }
    for (final chat in _chats) {
      unawaited(chat.activeTurnSubscription?.cancel());
    }
    final attachments = <ChatAttachment>[
      ..._pendingAttachments,
      for (final chat in _chats)
        for (final queued in chat.queuedInputs) ...queued.attachments,
    ];
    unawaited(deleteTemporaryChatAttachments(attachments));
    final uploadRoot = _uploadRoot;
    if (uploadRoot != null) {
      unawaited(uploadRoot.delete(recursive: true).catchError((_) {}));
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
        if (_activeWorkspacePath.trim().isEmpty) {
          _activeWorkspacePath = normalizeWorkspacePath(session.cwd);
        }
        final activeChat = _activeChat;
        activeChat.context = activeChat.isReusableEmptyChat
            ? freshChatRuntimeContext(session)
            : RuntimeContext(
                used: session.contextUsed,
                max: session.contextMax,
              );
        _status = 'ready';
      });
      unawaited(_loadWorkspacePanels());
      unawaited(_loadSettings());
      unawaited(_loadProviders());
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

  Future<RuntimeSettings?> _fetchAndApplySettings() async {
    try {
      final settings = await widget.api.fetchSettings();
      if (!mounted) {
        return settings;
      }
      setState(() {
        _settings = settings;
      });
      return settings;
    } catch (_) {
      // Settings are optional for older runtime servers.
      return null;
    }
  }

  Future<void> _loadSettings() async {
    await _fetchAndApplySettings();
  }

  Future<void> _saveRawSettingsJSON(String scope, String rawJson) async {
    setState(() {
      _status = 'saving settings';
    });
    try {
      final settings =
          await widget.api.updateRawSettings(rawJson, scope: scope);
      if (!mounted) {
        return;
      }
      setState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        _status = 'settings saved';
      });
      unawaited(_loadProviders());
      unawaited(_loadWorkspacePanels());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'settings failed';
        _messages.add(ChatMessage.assistant('Settings save failed: $error'));
      });
      rethrow;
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

  Future<void> _loadProviders() async {
    setState(() {
      _providerLoading = true;
      _modelLoading = true;
      _providerError = '';
      _modelError = '';
    });
    List<String> models = _modelChoices;
    String modelError = '';
    try {
      final providers = await widget.api.fetchProviders();
      try {
        final fetchedModels = await widget.api.fetchProviderModels();
        models = fetchedModels;
      } catch (error) {
        models = const [];
        modelError = error.toString();
      }
      if (!mounted) {
        return;
      }
      setState(() {
        _providerChoices = providers;
        _modelChoices = models;
        _providerLoading = false;
        _modelLoading = false;
        _modelError = modelError;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _providerChoices = const [];
        _providerError = error.toString();
        _providerLoading = false;
        _modelLoading = false;
      });
    }
  }

  Future<void> _switchProvider(
    RuntimeProviderChoice choice, {
    String? model,
  }) async {
    if (!choice.available) {
      setState(() {
        _status = choice.detail.trim().isEmpty
            ? '${choice.label} unavailable'
            : choice.detail;
      });
      return;
    }
    setState(() {
      _providerLoading = true;
      _modelLoading = true;
      _providerError = '';
      _modelError = '';
      _status = model == null ? 'switching provider' : 'switching model';
    });
    try {
      final provider = await widget.api.switchProvider(
        choice.id,
        model: model,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        final session = _session;
        if (session != null) {
          _session = session.copyWith(
            model: provider.model.isEmpty ? null : provider.model,
            provider: provider.provider.isEmpty
                ? (provider.id.isEmpty ? null : provider.id)
                : provider.provider,
            contextMax: provider.contextMax == 0 ? null : provider.contextMax,
          );
        }
        _providerChoices = markActiveProviderChoice(
          _providerChoices,
          provider.id.isEmpty ? choice.id : provider.id,
        );
        _providerLoading = false;
        _modelLoading = false;
        _status = model == null ? 'provider switched' : 'model switched';
      });
      unawaited(_loadProviders());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _providerLoading = false;
        _modelLoading = false;
        _providerError = error.toString();
        _status = model == null ? 'provider switch failed' : 'model failed';
        _messages.add(
          ChatMessage.assistant(model == null
              ? 'Provider switch failed: $error'
              : 'Model switch failed: $error'),
        );
      });
    }
  }

  Future<void> _switchModel(String model) async {
    final trimmed = model.trim();
    if (trimmed.isEmpty) {
      return;
    }
    final choice = activeProviderChoice(_providerChoices, _session);
    if (choice == null) {
      setState(() {
        _status = 'provider missing';
        _messages.add(ChatMessage.assistant(
            'Select a provider before switching the model.'));
      });
      return;
    }
    await _switchProvider(choice, model: trimmed);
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
      final workspacePath = _workspacePath;
      final activeChatId = _activeChat.id;
      final files = await widget.api.fetchFiles(cwd: workspacePath);
      final chatHistory =
          await widget.api.fetchProjectChatHistory(cwd: workspacePath);
      var todos = _workspaceTodos;
      try {
        todos = await widget.api.fetchTodos(
          chatId: activeChatId,
          cwd: workspacePath,
        );
      } catch (_) {
        // Older web UI bridges may not expose persisted todos yet.
      }
      final diff = await widget.api.fetchDiff(cwd: workspacePath);
      RuntimeGitStatus? gitStatus = _gitStatus;
      try {
        gitStatus = await widget.api.fetchGitStatus(
          fallbackCwd: workspacePath,
          cwd: workspacePath,
        );
      } catch (_) {
        // Git status is optional for the composer branch control.
      }
      if (!mounted) {
        return;
      }
      if (!sameWorkspacePath(workspacePath, _workspacePath)) {
        return;
      }
      setState(() {
        _projectRoot = files;
        _chatHistory = _visibleSavedChatHistoryForWorkspace(
          workspacePath,
          chatHistory,
        );
        _workspaceTodos = todos;
        _diff = diff;
        _gitStatus = gitStatus;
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
      final diff = await widget.api.fetchDiff(cwd: _workspacePath);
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

  Future<void> _checkoutGitBranch(String branch) async {
    final trimmed = branch.trim();
    if (trimmed.isEmpty) {
      return;
    }
    setState(() {
      _status = 'switching branch';
    });
    try {
      final workspacePath = _workspacePath;
      final status = await widget.api.checkoutGitBranch(
        trimmed,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      final diff = await widget.api.fetchDiff(cwd: workspacePath);
      if (!mounted) {
        return;
      }
      setState(() {
        _gitStatus = status;
        _diff = diff;
        _status = 'branch switched';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'branch switch failed';
      });
    }
  }

  Future<void> _refreshTodos() async {
    try {
      final activeChatId = _activeChat.id;
      final todos = await widget.api.fetchTodos(
        chatId: activeChatId,
        cwd: _workspacePath,
      );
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

  String get _runtimeWorkspacePath {
    final sessionCWD = _session?.cwd.trim();
    if (sessionCWD != null && sessionCWD.isNotEmpty) {
      return normalizeWorkspacePath(sessionCWD);
    }
    final rootPath = _projectRoot?.path.trim();
    if (rootPath != null && rootPath.isNotEmpty) {
      return normalizeWorkspacePath(rootPath);
    }
    return normalizeWorkspacePath(io.Directory.current.path);
  }

  String get _workspacePath {
    final active = _activeWorkspacePath.trim();
    if (active.isNotEmpty) {
      return normalizeWorkspacePath(active);
    }
    return _runtimeWorkspacePath;
  }

  String get _terminalWorkspaceCWD {
    return _workspacePath;
  }

  void _startNewLocalChat() {
    setState(() {
      _createLocalChat(activate: true);
      _workspaceTodos = const [];
    });
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  void _insertPrompt(String prompt) {
    _inputController.text = prompt;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    _focusNode.requestFocus();
  }

  Future<void> _submitPrompt(String prompt) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty) {
      return;
    }
    _inputController.text = trimmed;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    await _sendCurrentInput();
  }

  ChatConversation? _chatById(String id) {
    final target = id.trim();
    if (target.isEmpty) {
      return null;
    }
    for (final chat in _chats) {
      if (chat.id == target && _chatBelongsToActiveWorkspace(chat)) {
        return chat;
      }
    }
    return null;
  }

  void _openProjectHistory(ProjectChatHistoryItem item) {
    final chatId = item.chatId.trim();
    if (chatId.isNotEmpty) {
      if (_chatById(chatId) != null) {
        setState(() {
          _activeChatId = chatId;
          _workspaceTodos = const [];
        });
        unawaited(_refreshTodos());
        _focusNode.requestFocus();
        return;
      }
      setState(() {
        _status = 'loading chat';
        _workspaceTodos = const [];
      });
      unawaited(_loadProjectHistoryConversation(item));
      _focusNode.requestFocus();
      return;
    }
    _insertPrompt(
      'Continue from project chat "${item.title}" and use the current project context.',
    );
  }

  Future<void> _loadProjectHistoryConversation(
    ProjectChatHistoryItem item,
  ) async {
    try {
      final conversation = await widget.api.fetchProjectChatConversation(
        item.chatId,
        cwd: _workspacePath,
      );
      if (!mounted) {
        return;
      }
      final loaded = conversation.toChatConversation(
        context: freshChatRuntimeContext(_session),
        workspacePath: _workspacePath,
      );
      setState(() {
        final index = _chats.indexWhere((chat) => chat.id == loaded.id);
        if (index >= 0) {
          _chats[index] = loaded;
        } else {
          _chats.insert(0, loaded);
        }
        _activeChatId = loaded.id;
        _workspaceTodos = const [];
        _status = 'ready';
      });
      unawaited(_refreshTodos());
      _scrollToBottom();
      _focusNode.requestFocus();
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'chat load failed';
      });
    }
  }

  Future<void> _archiveProjectChatHistory(ProjectChatHistoryItem item) async {
    final chatId = item.chatId.trim();
    if (chatId.isEmpty) {
      return;
    }
    final local = _chatById(chatId);
    if (item.running || local?.hasLiveWork == true) {
      setState(() {
        _status = 'chat is running';
      });
      return;
    }
    final confirmed = await _confirmChatHistoryAction(
      title: 'Archive chat?',
      message:
          'Hide "${item.title}" from this project chat history and keep it in archive storage.',
      action: 'Archive',
    );
    if (confirmed != true) {
      return;
    }
    setState(() {
      _status = 'archiving chat';
    });
    try {
      var archived = 0;
      if (!chatId.startsWith('local-')) {
        final result = await widget.api.archiveProjectChatHistory(
          chatId,
          cwd: _workspacePath,
        );
        archived += result.archived;
      }
      _finishProjectChatHistoryArchive(chatId, archived);
    } catch (error) {
      if (isArchiveFallbackError(error)) {
        try {
          final archived = await archiveLocalProjectChatHistoryFiles(
            workspacePath: _workspacePath,
            chatId: chatId,
          );
          if (!mounted) {
            return;
          }
          _finishProjectChatHistoryArchive(chatId, archived);
          return;
        } catch (_) {}
      }
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'archive chat failed';
        _messages.add(ChatMessage.assistant('Archive chat failed: $error'));
      });
    }
  }

  Future<void> _archiveAllProjectChatHistory() async {
    final history = _projectChatHistory;
    if (history.isEmpty) {
      setState(() {
        _status = 'chat history empty';
      });
      return;
    }
    final runningCount = history.where((item) => item.running).length;
    final confirmed = await _confirmChatHistoryAction(
      title: 'Archive project chat history?',
      message: runningCount > 0
          ? 'Archive saved chat history for this project. $runningCount running chat${runningCount == 1 ? '' : 's'} will stay in the sidebar.'
          : 'Archive all saved chat history for this project. Archived chats are hidden from the sidebar but kept on disk.',
      action: 'Archive all',
    );
    if (confirmed != true) {
      return;
    }
    final archivedIds = history
        .where((item) => !item.running)
        .map((item) => item.chatId)
        .where((id) => id.trim().isNotEmpty)
        .toList();
    setState(() {
      _status = 'archiving history';
    });
    try {
      final result =
          await widget.api.archiveAllProjectChatHistory(cwd: _workspacePath);
      _finishProjectChatHistoryArchiveAll(result.archived, archivedIds);
    } catch (error) {
      if (isArchiveFallbackError(error)) {
        try {
          final archived = await archiveLocalProjectChatHistoryFiles(
            workspacePath: _workspacePath,
          );
          if (!mounted) {
            return;
          }
          _finishProjectChatHistoryArchiveAll(archived, archivedIds);
          return;
        } catch (_) {}
      }
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'archive history failed';
        _messages.add(ChatMessage.assistant('Archive history failed: $error'));
      });
    }
  }

  void _finishProjectChatHistoryArchive(String chatId, int archived) {
    setState(() {
      _markChatHistoryArchived(_workspacePath, [chatId]);
      final totalArchived = archived + _removeLocalChatHistoryById(chatId);
      _chatHistory = _visibleSavedChatHistoryForWorkspace(
        _workspacePath,
        _chatHistory,
      );
      _ensureActiveChatForWorkspace();
      _workspaceTodos = const [];
      _status = totalArchived > 0 ? 'chat archived' : 'chat not found';
    });
    unawaited(_loadWorkspacePanels());
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  void _finishProjectChatHistoryArchiveAll(
    int archived,
    Iterable<String> archivedIds,
  ) {
    setState(() {
      _markChatHistoryArchived(_workspacePath, archivedIds);
      final totalArchived =
          archived + _removeLocalChatHistoryForActiveWorkspace();
      _chatHistory = _visibleSavedChatHistoryForWorkspace(
        _workspacePath,
        _chatHistory,
      );
      _ensureActiveChatForWorkspace();
      _workspaceTodos = const [];
      _status =
          totalArchived > 0 ? 'chat history archived' : 'chat history empty';
    });
    unawaited(_loadWorkspacePanels());
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  Future<bool?> _confirmChatHistoryAction({
    required String title,
    required String message,
    required String action,
    bool destructive = false,
  }) {
    return showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: _surface,
        title: Text(title, style: const TextStyle(color: _text)),
        content: Text(message, style: const TextStyle(color: _muted)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            style: destructive
                ? FilledButton.styleFrom(backgroundColor: _red)
                : null,
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(action),
          ),
        ],
      ),
    );
  }

  int _removeLocalChatHistoryById(String chatId) {
    var removed = 0;
    _chats.removeWhere((chat) {
      if (chat.id != chatId ||
          !_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork) {
        return false;
      }
      removed++;
      return true;
    });
    return removed;
  }

  int _removeLocalChatHistoryForActiveWorkspace() {
    var removed = 0;
    _chats.removeWhere((chat) {
      if (!_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork ||
          chat.isReusableEmptyChat) {
        return false;
      }
      removed++;
      return true;
    });
    return removed;
  }

  void _markChatHistoryArchived(String workspacePath, Iterable<String> ids) {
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

  Set<String> _archivedChatHistoryIdsForWorkspace(String workspacePath) {
    return _archivedChatHistoryIds[normalizeWorkspacePath(workspacePath)] ??
        const <String>{};
  }

  List<ProjectChatHistoryItem> _visibleSavedChatHistoryForWorkspace(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    return filterArchivedChatHistory(
      history,
      _archivedChatHistoryIdsForWorkspace(workspacePath),
    );
  }

  void _ensureActiveChatForWorkspace() {
    for (final chat in _chats) {
      if (_chatBelongsToActiveWorkspace(chat)) {
        _activeChatId = chat.id;
        return;
      }
    }
    _createLocalChat(activate: true);
  }

  String get _activeChatTitle {
    return _activeChat.resolvedTitle;
  }

  List<ProjectChatHistoryItem> get _projectChatHistory {
    final local = _chats
        .where(_chatBelongsToActiveWorkspace)
        .where(chatVisibleInProjectHistory)
        .map((chat) => ProjectChatHistoryItem.fromChat(
              chat,
              active: chat.id == _activeChatId,
            ))
        .toList();
    final seen = <String>{};
    final merged = <ProjectChatHistoryItem>[];
    final archived = _archivedChatHistoryIdsForWorkspace(_workspacePath);
    for (final item in filterArchivedChatHistory(
      [...local, ..._chatHistory],
      archived,
    )) {
      final id = item.chatId.trim();
      if (id.isEmpty || !seen.add(id)) {
        continue;
      }
      merged.add(item);
    }
    return merged;
  }

  String get _projectName {
    final activeProject = _activeSidebarProject;
    if (activeProject.name.trim().isNotEmpty) {
      return activeProject.name.trim();
    }
    return projectNameFromPath(_workspacePath, fallback: 'taste-code');
  }

  SidebarProject get _activeSidebarProject {
    final path = _workspacePath;
    for (final project in _extraProjects) {
      if (sameWorkspacePath(project.path, path)) {
        return SidebarProject(
          name: project.name,
          path: normalizeWorkspacePath(project.path),
          active: true,
          runtime: sameWorkspacePath(project.path, _runtimeWorkspacePath),
        );
      }
    }
    final rootName = _projectRoot?.name.trim() ?? '';
    return SidebarProject(
      name: rootName.isEmpty
          ? projectNameFromPath(path, fallback: 'taste-code')
          : rootName,
      path: path,
      active: true,
      runtime: sameWorkspacePath(path, _runtimeWorkspacePath),
    );
  }

  List<SidebarProject> get _sidebarProjects {
    final runtimePath = _runtimeWorkspacePath;
    final activePath = _workspacePath;
    final runtimeProject = SidebarProject(
      name: projectNameFromPath(runtimePath, fallback: 'taste-code'),
      path: runtimePath,
      active: sameWorkspacePath(activePath, runtimePath),
      runtime: true,
    );
    return [
      runtimeProject,
      for (final project in _extraProjects)
        if (project.path.trim().isNotEmpty &&
            !sameWorkspacePath(project.path, runtimePath))
          SidebarProject(
            name: project.name,
            path: normalizeWorkspacePath(project.path),
            active: sameWorkspacePath(project.path, activePath),
            runtime: false,
          ),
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

  TurnToolSummary? get _latestTurnChangeSummary {
    return latestTurnChangeSummary(_activeChat.messages);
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
    final normalizedProject = SidebarProject(
      name: project.name,
      path: normalizeWorkspacePath(project.path),
    );
    setState(() {
      _extraProjects = [
        normalizedProject,
        for (final item in _extraProjects)
          if (!sameWorkspacePath(item.path, normalizedProject.path)) item,
      ];
      _activeWorkspacePath = normalizedProject.path;
      _projectHistoryExpanded = true;
      _workspaceTodos = const [];
      _chatHistory = const [];
      _selectedArtifactPath = '';
      _diff = null;
      _gitStatus = null;
      _status = 'project opened';
      _createLocalChat(activate: true);
    });
    unawaited(_loadWorkspacePanels());
    _focusNode.requestFocus();
  }

  void _openSidebarProject(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (sameWorkspacePath(path, _workspacePath)) {
      setState(() {
        _projectHistoryExpanded = true;
      });
      return;
    }
    setState(() {
      _activeWorkspacePath = path;
      _projectHistoryExpanded = true;
      _workspaceTodos = const [];
      _chatHistory = const [];
      _selectedArtifactPath = '';
      _diff = null;
      _gitStatus = null;
      _status = 'workspace selected';
      _createLocalChat(activate: true);
    });
    unawaited(_loadWorkspacePanels());
    _focusNode.requestFocus();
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
        onReload: _fetchAndApplySettings,
        onSaveRawSettings: _saveRawSettingsJSON,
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
      unawaited(_addAttachmentFiles(files));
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

  Future<void> _addAttachmentFiles(Iterable<XFile> files) async {
    await _addAttachmentPaths(files.map((file) => file.path));
  }

  Future<io.Directory> _ensureUploadRoot() async {
    final existing = _uploadRoot;
    if (existing != null && await existing.exists()) {
      return existing;
    }
    final created = await io.Directory.systemTemp.createTemp(
      'tastecode_ui_uploads_',
    );
    _uploadRoot = created;
    return created;
  }

  Future<void> _addAttachmentPaths(Iterable<String> paths) async {
    final next = <ChatAttachment>[
      ..._pendingAttachments,
    ];
    final seen = next.map((item) => item.path).toSet();
    for (final rawPath in paths) {
      final path = rawPath.trim();
      if (path.isEmpty) {
        continue;
      }
      try {
        final root = await _ensureUploadRoot();
        final attachment = await createTemporaryChatAttachmentFromPath(
          path,
          uploadRoot: root.path,
        );
        if (seen.add(attachment.path)) {
          next.add(attachment);
        } else {
          unawaited(deleteTemporaryChatAttachments([attachment]));
        }
      } catch (error) {
        if (!mounted) {
          return;
        }
        setState(() {
          _status = 'upload failed';
          _messages.add(
            ChatMessage.assistant(
                'Upload failed for ${_basename(path)}: $error'),
          );
        });
      }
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
    unawaited(deleteTemporaryChatAttachments([attachment]));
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
    unawaited(deleteTemporaryChatAttachments(queued.attachments));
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
    try {
      await widget.api.stopTurn(
        chatId: chat.id,
        workspaceRoot: chat.workspacePath,
      );
    } catch (_) {
      // Older runtime servers may not expose explicit stop yet.
    }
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
      subscription = widget.api
          .streamTurn(
        queued.input,
        chatId: chat.id,
        workspaceRoot: chat.workspacePath,
      )
          .listen(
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
      _flushPendingAssistantText(chat: chat);
      setState(() {
        final assistant = _ensureAssistantForChat(chat);
        assistant.appendText('\nError: $error');
        assistant.markTurnDone();
        chat.status = 'error';
      });
      _scrollToBottomIfActive(chat);
    } finally {
      unawaited(deleteTemporaryChatAttachments(queued.attachments));
      if (mounted) {
        QueuedChatInput? nextQueued;
        _flushPendingAssistantText(chat: chat);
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
    if (event.type == 'text') {
      _queueAssistantText(chat, event.text);
      return;
    }
    _flushPendingAssistantText(chat: chat);
    setState(() {
      switch (event.type) {
        case 'queued':
          chat.status = 'queued behind active turn';
          break;
        case 'start':
          chat.status = 'running';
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
            if (provider.provider.trim().isNotEmpty) {
              _providerChoices =
                  markActiveProviderChoice(_providerChoices, provider.provider);
            }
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
        case 'heartbeat':
          if (chat.status.trim().isEmpty) {
            chat.status = 'running';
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
              if (provider.provider.trim().isNotEmpty) {
                _providerChoices = markActiveProviderChoice(
                    _providerChoices, provider.provider);
              }
            }
          }
          assistant.markTurnDone();
          chat.status = 'ready';
          break;
      }
    });
    _scrollToBottomIfActive(chat);
  }

  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    final buffer = _pendingAssistantText.putIfAbsent(
      chat.id,
      () => StringBuffer(),
    );
    buffer.write(text);
    _scheduleAssistantTextFlush();
  }

  void _scheduleAssistantTextFlush() {
    _streamTextFlushTimer ??= Timer(
      const Duration(milliseconds: 32),
      _flushPendingAssistantText,
    );
  }

  void _flushPendingAssistantText({ChatConversation? chat}) {
    if (_pendingAssistantText.isEmpty) {
      _streamTextFlushTimer?.cancel();
      _streamTextFlushTimer = null;
      return;
    }
    _streamTextFlushTimer?.cancel();
    _streamTextFlushTimer = null;
    final targetChatID = chat?.id;
    final entries = <MapEntry<String, String>>[];
    for (final entry in _pendingAssistantText.entries.toList()) {
      if (targetChatID != null && entry.key != targetChatID) {
        continue;
      }
      final text = entry.value.toString();
      if (text.isNotEmpty) {
        entries.add(MapEntry(entry.key, text));
      }
      _pendingAssistantText.remove(entry.key);
    }
    if (entries.isEmpty) {
      if (_pendingAssistantText.isNotEmpty) {
        _scheduleAssistantTextFlush();
      }
      return;
    }
    if (!mounted) {
      return;
    }
    var shouldScrollActive = false;
    setState(() {
      for (final entry in entries) {
        final target = _chatById(entry.key);
        if (target == null) {
          continue;
        }
        _ensureAssistantForChat(target).appendText(entry.value);
        if (target.id == _activeChatId) {
          shouldScrollActive = true;
        }
      }
    });
    if (shouldScrollActive) {
      _scrollToBottom(immediate: true);
    }
    if (_pendingAssistantText.isNotEmpty) {
      _scheduleAssistantTextFlush();
    }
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

  void _scrollToBottomIfActive(
    ChatConversation chat, {
    bool immediate = false,
  }) {
    if (chat.id == _activeChatId) {
      _scrollToBottom(immediate: immediate);
    }
  }

  void _scrollToBottom({bool immediate = false}) {
    if (_scrollToBottomScheduled) {
      return;
    }
    _scrollToBottomScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted) {
        return;
      }
      if (!_scrollController.hasClients) {
        return;
      }
      final target = _scrollController.position.maxScrollExtent;
      if (immediate) {
        _scrollController.jumpTo(target);
        return;
      }
      _scrollController.animateTo(
        target,
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOut,
      );
    });
  }

  Future<void> _copyActiveChatConversation() async {
    final chat = _activeChat;
    final transcript = formatChatConversationTranscript(chat);
    if (transcript.trim().isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('No conversation to copy')),
      );
      return;
    }
    await Clipboard.setData(ClipboardData(text: transcript));
    if (!mounted) {
      return;
    }
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text('${chat.messageCount} messages copied')),
    );
  }

  @override
  Widget build(BuildContext context) {
    final showNewChatLanding = _messages.isEmpty;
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
              uiMode: _uiMode,
              onToggleMode: () {
                setState(() {
                  _uiMode = toggledTasteCodeUIMode(_uiMode);
                  _status = _uiMode == TasteCodeUIMode.gsd
                      ? 'gsd mode'
                      : 'default mode';
                });
              },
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
              onCopyConversation: _copyActiveChatConversation,
              onOpenWorkspaceFolder: () =>
                  _revealSidebarProject(_activeSidebarProject),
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
                  final maxTerminalHeight =
                      math.max(180.0, constraints.maxHeight - 96);
                  final minTerminalHeight =
                      math.min(_minTerminalPanelHeight, maxTerminalHeight);
                  final terminalHeight = _terminalPanelHeight
                      .clamp(minTerminalHeight, maxTerminalHeight)
                      .toDouble();
                  return Column(
                    children: [
                      Expanded(
                        child: Stack(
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
                                        searchController:
                                            _sidebarSearchController,
                                        searchFocusNode:
                                            _sidebarSearchFocusNode,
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
                                        onToggleProjectHistory:
                                            _toggleProjectHistory,
                                        onInsertCommand: _insertPrompt,
                                        onOpenHistory: _openProjectHistory,
                                        onArchiveHistory:
                                            _archiveProjectChatHistory,
                                        onArchiveAllHistory:
                                            _archiveAllProjectChatHistory,
                                        onOpenSettings: _openSettingsDialog,
                                        onOpenPlugins: _openPluginManagerDialog,
                                        onRefresh: _loadWorkspacePanels,
                                        workspacePath: _workspacePath,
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
                                        Expanded(
                                          child: showNewChatLanding
                                              ? _buildNewChatLanding()
                                              : _buildConversation(),
                                        ),
                                        if (!showNewChatLanding)
                                          _buildComposer(),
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
                                        latestTurnSummary:
                                            _latestTurnChangeSummary,
                                        selectedArtifactPath:
                                            _selectedArtifactPath,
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
                                  onClose: () =>
                                      _setDeveloperLogsVisible(false),
                                ),
                              ),
                          ],
                        ),
                      ),
                      if (_terminalVisible)
                        SizedBox(
                          height: terminalHeight,
                          width: double.infinity,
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
                            onResizeHeight: (deltaY) {
                              setState(() {
                                _terminalPanelHeight = (_terminalPanelHeight -
                                        deltaY)
                                    .clamp(minTerminalHeight, maxTerminalHeight)
                                    .toDouble();
                              });
                            },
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

  Widget _buildComposer({
    EdgeInsetsGeometry padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
  }) {
    return _Composer(
      controller: _inputController,
      focusNode: _focusNode,
      busy: _busy,
      session: _session,
      gitStatus: _gitStatus,
      permissionMode: _activePermissionMode,
      contextWindow: _context,
      status: _status,
      providerChoices: _providerChoices,
      modelChoices: _modelChoices,
      providerLoading: _providerLoading,
      modelLoading: _modelLoading,
      providerError: _providerError,
      modelError: _modelError,
      todos: _activeTodoPopupTodos,
      attachments: _pendingAttachments,
      queuedInputs: _queuedInputs,
      dropActive: _attachmentDropActive,
      padding: padding,
      onInsertQuickPrompt: _insertPrompt,
      onPickAttachments: _pickAttachments,
      onFilesDropped: (files) => unawaited(_addAttachmentFiles(files)),
      onRemoveAttachment: _removeAttachment,
      onRemoveQueuedInput: _removeQueuedInput,
      onDropActiveChanged: _setAttachmentDropActive,
      onSelectPermissionMode: _setPermissionMode,
      onSelectProvider: _switchProvider,
      onSelectModel: _switchModel,
      onCheckoutBranch: _checkoutGitBranch,
      onStopTurn: _stopActiveChatTurn,
      onSubmit: _sendCurrentInput,
    );
  }

  Widget _buildNewChatLanding() {
    return Container(
      color: _surface,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final minHeight =
              constraints.maxHeight > 56 ? constraints.maxHeight - 56 : 0.0;
          return SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(24, 28, 24, 28),
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: minHeight),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 850),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (_uiMode == TasteCodeUIMode.gsd)
                        _GSDProductBuilderLanding(
                          projectName: _projectName,
                          workspacePath: _workspacePath,
                          projectRoot: _projectRoot,
                          onInsertPrompt: _insertPrompt,
                          onRunPrompt: _submitPrompt,
                        )
                      else
                        _NewChatWelcomeBanner(projectName: _projectName),
                      const SizedBox(height: 24),
                      _buildComposer(padding: EdgeInsets.zero),
                      const SizedBox(height: 18),
                      _NewChatGuide(onInsertPrompt: _insertPrompt),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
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
          final message = _messages[index];
          return _ConversationEntrance(
            key: ValueKey(
              '${message.role.name}-${message.startedAt.microsecondsSinceEpoch}-$index',
            ),
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 850),
                child: _MessageView(
                  message: message,
                  onAnswerAsk: _answerAsk,
                  onStopTurn: _stopActiveChatTurn,
                  workspacePath: _workspacePath,
                  onShowArtifactInReview: _showArtifactInReview,
                  onOpenArtifact: _openArtifact,
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  void _showArtifactInReview(String path) {
    final reviewPath = artifactReviewPath(path, _workspacePath);
    if (reviewPath.trim().isEmpty) {
      return;
    }
    setState(() {
      _selectedArtifactPath = reviewPath;
      _rightPanelVisible = true;
      _reviewMode = ReviewPanelMode.review;
    });
  }

  Future<void> _openArtifact(
    String path,
    ArtifactOpenAction action,
  ) async {
    final absolutePath = artifactAbsolutePath(path, _workspacePath);
    if (absolutePath.trim().isEmpty) {
      return;
    }
    if (action == ArtifactOpenAction.copyPath) {
      await Clipboard.setData(ClipboardData(text: absolutePath));
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Artifact path copied')),
        );
      }
      return;
    }
    try {
      final result = await openArtifactPath(
        absolutePath,
        action,
      );
      if (!mounted) {
        return;
      }
      if (result.trim().isNotEmpty) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(result)),
        );
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Open artifact failed: $error')),
      );
    }
  }
}

class _ConversationEntrance extends StatefulWidget {
  const _ConversationEntrance({
    super.key,
    required this.child,
  });

  final Widget child;

  @override
  State<_ConversationEntrance> createState() => _ConversationEntranceState();
}

class _ConversationEntranceState extends State<_ConversationEntrance>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final Animation<double> _opacity;
  late final Animation<Offset> _offset;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 260),
    );
    final curve = CurvedAnimation(
      parent: _controller,
      curve: Curves.easeOutCubic,
    );
    _opacity = Tween<double>(begin: 0, end: 1).animate(curve);
    _offset = Tween<Offset>(
      begin: const Offset(0, 0.025),
      end: Offset.zero,
    ).animate(curve);
    _controller.forward();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _opacity,
      child: SlideTransition(
        position: _offset,
        child: widget.child,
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
    required this.uiMode,
    required this.onToggleMode,
    required this.onToggleLeftSidebar,
    required this.onToggleReviewPanel,
    required this.onNewChat,
    required this.onRefreshWorkspace,
    required this.onPrepareCommit,
    required this.onCopyConversation,
    required this.onOpenWorkspaceFolder,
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
  final TasteCodeUIMode uiMode;
  final VoidCallback onToggleMode;
  final VoidCallback onToggleLeftSidebar;
  final VoidCallback onToggleReviewPanel;
  final VoidCallback onNewChat;
  final Future<void> Function() onRefreshWorkspace;
  final VoidCallback onPrepareCommit;
  final VoidCallback onCopyConversation;
  final VoidCallback onOpenWorkspaceFolder;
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
                      fontWeight: FontWeight.w400,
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
                      fontSize: 14,
                      fontWeight: FontWeight.w400,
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
                        fontWeight: FontWeight.w400,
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
            tooltip: tasteCodeUIModeTooltip(uiMode),
            icon: uiMode == TasteCodeUIMode.gsd
                ? Icons.route_outlined
                : Icons.chat_bubble_outline,
            selected: uiMode == TasteCodeUIMode.gsd,
            onPressed: onToggleMode,
          ),
          const SizedBox(width: 8),
          _ModeBadge(mode: uiMode, onPressed: onToggleMode),
          const SizedBox(width: 8),
          _HeaderIconButton(
            tooltip: 'Copy chat',
            icon: Icons.copy_all_outlined,
            onPressed: onCopyConversation,
          ),
          const _TerminalSplitDivider(axis: Axis.vertical),
          _HeaderIconButton(
            tooltip: terminalVisible ? 'Hide terminal' : 'Show terminal',
            icon: terminalVisible ? Icons.keyboard_hide : Icons.terminal,
            onPressed: onToggleTerminal,
          ),
          const _TerminalSplitDivider(axis: Axis.vertical),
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
              tooltip: 'Open project folder • $apiBaseUrl',
              icon: Icons.folder_open_outlined,
              onPressed: onOpenWorkspaceFolder,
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

class _ModeBadge extends StatelessWidget {
  const _ModeBadge({required this.mode, required this.onPressed});

  final TasteCodeUIMode mode;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final selected = mode == TasteCodeUIMode.gsd;
    return Tooltip(
      message: tasteCodeUIModeTooltip(mode),
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onPressed,
        child: Container(
          height: 30,
          padding: const EdgeInsets.symmetric(horizontal: 11),
          decoration: BoxDecoration(
            color: selected ? const Color(0x1ff0d35a) : const Color(0x0fffffff),
            borderRadius: BorderRadius.circular(999),
            border: Border.all(
              color:
                  selected ? const Color(0x66f0d35a) : const Color(0x223b4352),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                selected ? Icons.route_outlined : Icons.chat_bubble_outline,
                size: 14,
                color: selected ? _yellow : _muted,
              ),
              const SizedBox(width: 6),
              Text(
                tasteCodeUIModeLabel(mode),
                style: TextStyle(
                  color: selected ? _yellow : _muted,
                  fontSize: 12,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ],
          ),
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
              style: TextStyle(color: _text, fontWeight: FontWeight.w400),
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
            style: const TextStyle(color: _green, fontWeight: FontWeight.w400),
          ),
          const SizedBox(width: 4),
          Text(
            '-${totals.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w400),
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
    required this.onStopTurn,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final ChatMessage message;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final isUser = message.role == MessageRole.user;
    final now = DateTime.now();
    final turnSummary = message.turnDone && message.tools.isNotEmpty
        ? buildTurnToolSummary(message.tools.values.toList())
        : null;
    final copyText = formatChatMessageCopyText(message);
    if (isUser) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: LayoutBuilder(
          builder: (context, constraints) {
            final copyButtonWidth = copyText.trim().isNotEmpty ? 34.0 : 0.0;
            final maxBubbleWidth = math.min(
              620.0,
              math.max(180.0, constraints.maxWidth - copyButtonWidth),
            );
            return Align(
              alignment: Alignment.centerRight,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  if (copyText.trim().isNotEmpty) ...[
                    _MessageCopyButton(
                      tooltip: 'Copy prompt',
                      onPressed: () => copyChatMessageText(context, message),
                    ),
                    const SizedBox(width: 6),
                  ],
                  ConstrainedBox(
                    constraints: BoxConstraints(maxWidth: maxBubbleWidth),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 16, vertical: 10),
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
                ],
              ),
            );
          },
        ),
      );
    }
    return AnimatedSize(
      duration: const Duration(milliseconds: 220),
      curve: Curves.easeOutCubic,
      alignment: Alignment.topCenter,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(vertical: 18),
        decoration: const BoxDecoration(
          border: Border(bottom: BorderSide(color: _line)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: _AssistantTurnStatusLine(message: message, now: now),
                ),
                if (copyText.trim().isNotEmpty)
                  _MessageCopyButton(
                    tooltip: 'Copy response',
                    onPressed: () => copyChatMessageText(context, message),
                  ),
              ],
            ),
            if (message.displayElements.isNotEmpty) ...[
              const SizedBox(height: 10),
              ..._buildConversationElementWidgets(
                message.displayElements,
                onAnswerAsk: onAnswerAsk,
                onStopTurn: onStopTurn,
                selectableText: message.turnDone,
                workspacePath: workspacePath,
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenArtifact: onOpenArtifact,
              ),
            ] else if (!message.turnDone) ...[
              const SizedBox(height: 12),
              const _AssistantThinkingLine(),
            ],
            if (!message.turnDone && message.displayElements.isNotEmpty) ...[
              const SizedBox(height: 8),
              const _StreamingCursorLine(),
            ],
            if (turnSummary != null && turnSummary.hasChanges) ...[
              const SizedBox(height: 12),
              _TurnSummaryCard(
                summary: turnSummary,
                workspacePath: workspacePath,
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenArtifact: onOpenArtifact,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _MessageCopyButton extends StatelessWidget {
  const _MessageCopyButton({
    required this.tooltip,
    required this.onPressed,
  });

  final String tooltip;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: onPressed,
        child: Container(
          width: 28,
          height: 28,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(9),
          ),
          child: const Icon(
            Icons.content_copy,
            size: 14,
            color: _muted,
          ),
        ),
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
    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 180),
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeOutCubic,
      child: Row(
        key: ValueKey(active),
        mainAxisSize: MainAxisSize.min,
        children: [
          if (active) ...[
            const _WorkingPulse(size: 13, color: _blue),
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
              fontWeight: FontWeight.w400,
            ),
          ),
        ],
      ),
    );
  }
}

class _AssistantThinkingLine extends StatelessWidget {
  const _AssistantThinkingLine();

  @override
  Widget build(BuildContext context) {
    return const Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _AnimatedDots(color: _muted),
        SizedBox(width: 8),
        Text(
          'Preparing response',
          style: TextStyle(
            color: _muted,
            fontSize: 12,
            fontWeight: FontWeight.w400,
          ),
        ),
      ],
    );
  }
}

class _StreamingCursorLine extends StatelessWidget {
  const _StreamingCursorLine();

  @override
  Widget build(BuildContext context) {
    return const Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _WorkingPulse(size: 7, color: _yellow),
        SizedBox(width: 7),
        _AnimatedDots(color: _muted),
      ],
    );
  }
}

class _ArtifactLinkWrap extends StatelessWidget {
  const _ArtifactLinkWrap({
    required this.links,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final List<ArtifactFileLink> links;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    if (links.isEmpty) {
      return const SizedBox.shrink();
    }
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final link in links.take(10))
          _ArtifactLinkChip(
            link: link,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenArtifact: onOpenArtifact,
          ),
      ],
    );
  }
}

class _ArtifactLinkChip extends StatelessWidget {
  const _ArtifactLinkChip({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowArtifactInReview(link.reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Tooltip(
          message: 'Left click to review, right click for actions',
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 360),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 3),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(
                    Icons.insert_drive_file_outlined,
                    size: 13,
                    color: _blue,
                  ),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      link.displayPath,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _blue,
                        fontSize: 12,
                        fontWeight: FontWeight.w400,
                        decoration: TextDecoration.underline,
                        decorationColor: _blue,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _InlineArtifactFileLink extends StatelessWidget {
  const _InlineArtifactFileLink({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
    this.color = _blue,
    this.fontSize = 12,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final Color color;
  final double fontSize;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowArtifactInReview(link.reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Text(
          link.displayPath,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: color,
            fontSize: fontSize,
            fontWeight: FontWeight.w400,
            decoration: TextDecoration.underline,
            decorationColor: color,
          ),
        ),
      ),
    );
  }
}

class _AnimatedDots extends StatefulWidget {
  const _AnimatedDots({required this.color});

  final Color color;

  @override
  State<_AnimatedDots> createState() => _AnimatedDotsState();
}

class _AnimatedDotsState extends State<_AnimatedDots>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 900),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (var index = 0; index < 3; index++)
              Opacity(
                opacity: _dotOpacity(index),
                child: Container(
                  width: 4,
                  height: 4,
                  margin: EdgeInsets.only(right: index == 2 ? 0 : 4),
                  decoration: BoxDecoration(
                    color: widget.color,
                    shape: BoxShape.circle,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  double _dotOpacity(int index) {
    final shifted = (_controller.value + (index * 0.18)) % 1.0;
    if (shifted < 0.5) {
      return 0.3 + shifted * 1.4;
    }
    return 1.0 - ((shifted - 0.5) * 1.2).clamp(0.0, 0.7);
  }
}

class _WorkingPulse extends StatefulWidget {
  const _WorkingPulse({
    required this.size,
    required this.color,
  });

  final double size;
  final Color color;

  @override
  State<_WorkingPulse> createState() => _WorkingPulseState();
}

class _WorkingPulseState extends State<_WorkingPulse>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1050),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        final scale = 0.72 + (_controller.value * 0.28);
        final haloOpacity = 0.08 + (_controller.value * 0.22);
        return SizedBox(
          width: widget.size,
          height: widget.size,
          child: Stack(
            alignment: Alignment.center,
            children: [
              Transform.scale(
                scale: scale,
                child: Container(
                  width: widget.size,
                  height: widget.size,
                  decoration: BoxDecoration(
                    color: widget.color.withValues(alpha: haloOpacity),
                    shape: BoxShape.circle,
                  ),
                ),
              ),
              Container(
                width: widget.size * 0.48,
                height: widget.size * 0.48,
                decoration: BoxDecoration(
                  color: widget.color,
                  shape: BoxShape.circle,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

List<Widget> _buildConversationElementWidgets(
  List<ConversationElement> elements, {
  required Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk,
  required VoidCallback onStopTurn,
  required bool selectableText,
  required String workspacePath,
  required ValueChanged<String> onShowArtifactInReview,
  required Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact,
}) {
  final widgets = <Widget>[];
  final toolBuffer = <RuntimeTool>[];
  var blockIndex = 0;

  void addGap() {
    if (widgets.isNotEmpty) {
      widgets.add(const SizedBox(height: 12));
    }
  }

  void addAnimatedBlock(Widget child, String keySuffix) {
    widgets.add(_ConversationEntrance(
      key: ValueKey('conversation-block-${blockIndex++}-$keySuffix'),
      child: child,
    ));
  }

  void flushTools() {
    if (toolBuffer.isEmpty) {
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
        onOpenArtifact: onOpenArtifact,
      ),
      'tools',
    );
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
        addAnimatedBlock(
          _AssistantTextBlock(
            text: text,
            selectable: selectableText,
            workspacePath: workspacePath,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenArtifact: onOpenArtifact,
          ),
          'text',
        );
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
          addAnimatedBlock(
            _AskPromptView(ask: ask, onAnswer: onAnswerAsk),
            'ask-${ask.id}',
          );
        }
        break;
    }
  }
  flushTools();
  return widgets;
}

class _AssistantTextBlock extends StatelessWidget {
  const _AssistantTextBlock({
    required this.text,
    required this.selectable,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final String text;
  final bool selectable;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  static const _style = TextStyle(
    color: _text,
    height: 1.55,
    fontSize: _assistantBodyFontSize,
  );

  @override
  Widget build(BuildContext context) {
    final artifactLinks = extractArtifactFileLinks(text, workspacePath);
    Widget body;
    if (selectable) {
      body = _AssistantMarkdownBlock(
        text: text,
        selectable: true,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
      );
    } else if (_assistantTextLooksMarkdown(text)) {
      body = _StreamingAssistantMarkdownBlock(
        text: text,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
      );
    } else {
      body = _StreamingAssistantText(text: text, style: _style);
    }
    if (artifactLinks.isEmpty) {
      return body;
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        body,
        const SizedBox(height: 8),
        _ArtifactLinkWrap(
          links: artifactLinks,
          onShowArtifactInReview: onShowArtifactInReview,
          onOpenArtifact: onOpenArtifact,
        ),
      ],
    );
  }
}

class _AssistantMarkdownBlock extends StatelessWidget {
  const _AssistantMarkdownBlock({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
  });

  final String text;
  final bool selectable;
  final TextStyle baseStyle;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;

  @override
  Widget build(BuildContext context) {
    return MarkdownBody(
      data: text,
      selectable: selectable,
      softLineBreak: true,
      fitContent: false,
      styleSheet: _assistantMarkdownStyleSheet(context, baseStyle),
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
      onTapLink: (_, href, __) => _handleMarkdownHref(
        href,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
      ),
    );
  }
}

class _StreamingAssistantMarkdownBlock extends StatefulWidget {
  const _StreamingAssistantMarkdownBlock({
    required this.text,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
  });

  final String text;
  final TextStyle baseStyle;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;

  @override
  State<_StreamingAssistantMarkdownBlock> createState() =>
      _StreamingAssistantMarkdownBlockState();
}

class _StreamingAssistantMarkdownBlockState
    extends State<_StreamingAssistantMarkdownBlock> {
  var _generation = 0;
  var _previousLength = 0;

  @override
  void initState() {
    super.initState();
    _previousLength = widget.text.length;
  }

  @override
  void didUpdateWidget(covariant _StreamingAssistantMarkdownBlock oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text.length < _previousLength) {
      _generation++;
    }
    _previousLength = widget.text.length;
  }

  @override
  Widget build(BuildContext context) {
    final sections = _streamingTextSections(widget.text);
    if (sections.isEmpty) {
      return const SizedBox.shrink();
    }
    final styleSheet = _assistantMarkdownStyleSheet(context, widget.baseStyle);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < sections.length; index++)
          _StreamingRevealSection(
            key: ValueKey('stream-md-section-$_generation-$index'),
            delay: _streamingSectionDelay(index),
            child: MarkdownBody(
              data: sections[index],
              selectable: false,
              softLineBreak: true,
              fitContent: false,
              styleSheet: styleSheet,
              syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
              onTapLink: (_, href, __) => _handleMarkdownHref(
                href,
                workspacePath: widget.workspacePath,
                onShowArtifactInReview: widget.onShowArtifactInReview,
              ),
            ),
          ),
      ],
    );
  }
}

void _handleMarkdownHref(
  String? href, {
  required String workspacePath,
  required ValueChanged<String> onShowArtifactInReview,
}) {
  final value = href?.trim();
  if (value == null || value.isEmpty) {
    return;
  }
  final artifactPath = markdownArtifactPath(value, workspacePath);
  if (artifactPath.isNotEmpty) {
    onShowArtifactInReview(artifactPath);
    return;
  }
  _copyMarkdownHref(value);
}

void _copyMarkdownHref(String? href) {
  final value = href?.trim();
  if (value == null || value.isEmpty) {
    return;
  }
  Clipboard.setData(ClipboardData(text: value));
}

MarkdownStyleSheet _assistantMarkdownStyleSheet(
  BuildContext context,
  TextStyle baseStyle,
) {
  final body = baseStyle.copyWith(
    color: _text,
    fontWeight: FontWeight.w400,
    fontSize: _assistantBodyFontSize,
  );
  final compact = body.copyWith(fontSize: 13);
  final code = body.copyWith(
    color: const Color(0xfff7f2d4),
    fontFamily: 'Menlo',
    fontSize: 12,
    height: 1.45,
    backgroundColor: const Color(0x00000000),
  );

  return MarkdownStyleSheet.fromTheme(Theme.of(context)).copyWith(
    p: body,
    pPadding: const EdgeInsets.only(bottom: 7),
    a: body.copyWith(color: _blue, decoration: TextDecoration.underline),
    em: body.copyWith(color: _muted, fontStyle: FontStyle.italic),
    strong: body.copyWith(fontWeight: FontWeight.w400, color: _text),
    del: body.copyWith(
      color: _muted,
      decoration: TextDecoration.lineThrough,
    ),
    h1: body.copyWith(fontSize: 14, color: _yellow),
    h2: body.copyWith(fontSize: 14, color: _yellow),
    h3: body.copyWith(fontSize: 13, color: _text),
    h4: body.copyWith(fontSize: 13, color: _text),
    h5: compact,
    h6: compact.copyWith(color: _muted),
    h1Padding: const EdgeInsets.only(top: 4, bottom: 8),
    h2Padding: const EdgeInsets.only(top: 4, bottom: 7),
    h3Padding: const EdgeInsets.only(top: 2, bottom: 6),
    h4Padding: const EdgeInsets.only(top: 2, bottom: 5),
    h5Padding: const EdgeInsets.only(bottom: 5),
    h6Padding: const EdgeInsets.only(bottom: 5),
    code: code,
    codeblockPadding: const EdgeInsets.all(10),
    codeblockDecoration: BoxDecoration(
      color: const Color(0xff11151d),
      borderRadius: BorderRadius.circular(7),
      border: Border.all(color: const Color(0x553b4352)),
    ),
    blockquote: body.copyWith(color: _muted),
    blockquotePadding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
    blockquoteDecoration: BoxDecoration(
      color: const Color(0x12ffffff),
      border: const Border(left: BorderSide(color: _yellow, width: 2)),
      borderRadius: BorderRadius.circular(6),
    ),
    listBullet: body.copyWith(color: _yellow),
    listIndent: 20,
    listBulletPadding: const EdgeInsets.only(right: 6),
    checkbox: body.copyWith(color: _yellow),
    tableHead: compact.copyWith(color: _yellow),
    tableBody: compact,
    tableBorder: TableBorder.all(color: const Color(0x553b4352)),
    tableCellsPadding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableHeadCellsPadding:
        const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableCellsDecoration: const BoxDecoration(color: Color(0x0cffffff)),
    tableHeadCellsDecoration: const BoxDecoration(color: Color(0x18f0d35a)),
    horizontalRuleDecoration: const BoxDecoration(
      border: Border(top: BorderSide(color: _line)),
    ),
    blockSpacing: 7,
  );
}

class _TasteCodeMarkdownSyntaxHighlighter extends SyntaxHighlighter {
  static const _base = TextStyle(
    color: Color(0xfff2f4f8),
    fontFamily: 'Menlo',
    fontSize: 12,
    height: 1.45,
    fontWeight: FontWeight.w400,
  );

  @override
  TextSpan format(String source) {
    return TextSpan(
      style: _base,
      children: _diffCodeSpans(source),
    );
  }
}

bool _assistantTextLooksMarkdown(String text) {
  final value = text.trim();
  if (value.isEmpty) {
    return false;
  }
  if (value.contains('```') || value.contains('\n    ')) {
    return true;
  }
  final patterns = [
    RegExp(r'(^|\n)#{1,6}\s+\S'),
    RegExp(r'(^|\n)\s*[-*+]\s+\S'),
    RegExp(r'(^|\n)\s*\d+\.\s+\S'),
    RegExp(r'(^|\n)>\s+\S'),
    RegExp(r'\[[^\]]+\]\([^)]+\)'),
    RegExp(r'`[^`\n]+`'),
    RegExp(r'\*\*[^*\n]+\*\*|__[^_\n]+__'),
    RegExp(r'(^|\n)\|.+\|'),
  ];
  return patterns.any((pattern) => pattern.hasMatch(value));
}

class _StreamingAssistantText extends StatefulWidget {
  const _StreamingAssistantText({
    required this.text,
    required this.style,
  });

  final String text;
  final TextStyle style;

  @override
  State<_StreamingAssistantText> createState() =>
      _StreamingAssistantTextState();
}

class _StreamingAssistantTextState extends State<_StreamingAssistantText> {
  var _generation = 0;
  var _previousLength = 0;

  @override
  void initState() {
    super.initState();
    _previousLength = widget.text.length;
  }

  @override
  void didUpdateWidget(covariant _StreamingAssistantText oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text.length < _previousLength) {
      _generation++;
    }
    _previousLength = widget.text.length;
  }

  @override
  Widget build(BuildContext context) {
    final sections = _streamingTextSections(widget.text);
    if (sections.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < sections.length; index++)
          _StreamingRevealSection(
            key: ValueKey('stream-text-section-$_generation-$index'),
            delay: _streamingSectionDelay(index),
            child: Text(
              sections[index],
              style: widget.style,
              softWrap: true,
            ),
          ),
      ],
    );
  }
}

class _StreamingRevealSection extends StatefulWidget {
  const _StreamingRevealSection({
    super.key,
    required this.child,
    required this.delay,
  });

  final Widget child;
  final Duration delay;

  @override
  State<_StreamingRevealSection> createState() =>
      _StreamingRevealSectionState();
}

class _StreamingRevealSectionState extends State<_StreamingRevealSection>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  Timer? _delayTimer;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 300),
    );
    if (widget.delay == Duration.zero) {
      _controller.forward();
    } else {
      _delayTimer = Timer(widget.delay, () {
        if (mounted) {
          _controller.forward();
        }
      });
    }
  }

  @override
  void dispose() {
    _delayTimer?.cancel();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final value = Curves.easeOutCubic.transform(_controller.value);
        final blur = (1 - value) * 2.2;
        return Transform.translate(
          offset: Offset(0, (1 - value) * 8),
          child: Opacity(
            opacity: value.clamp(0.0, 1.0),
            child: ImageFiltered(
              imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
              child: child,
            ),
          ),
        );
      },
      child: widget.child,
    );
  }
}

List<String> _streamingTextSections(String text) {
  if (text.isEmpty) {
    return const [];
  }
  final sections = <String>[];
  final buffer = StringBuffer();
  var insideCodeFence = false;

  for (final match in RegExp(r'[^\n]*(?:\n|$)').allMatches(text)) {
    final line = match.group(0) ?? '';
    if (line.isEmpty) {
      continue;
    }
    buffer.write(line);
    final content =
        line.endsWith('\n') ? line.substring(0, line.length - 1) : line;
    final trimmed = content.trimLeft();
    if (trimmed.startsWith('```') || trimmed.startsWith('~~~')) {
      insideCodeFence = !insideCodeFence;
    }
    if (!insideCodeFence && content.trim().isEmpty && buffer.isNotEmpty) {
      sections.add(buffer.toString());
      buffer.clear();
    }
  }

  if (buffer.isNotEmpty) {
    sections.add(buffer.toString());
  }
  return sections;
}

Duration _streamingSectionDelay(int index) {
  return Duration(milliseconds: math.min(index * 45, 140));
}

class _TurnSummaryCard extends StatelessWidget {
  const _TurnSummaryCard({
    required this.summary,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final TurnToolSummary summary;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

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
                      fontWeight: FontWeight.w400,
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
                        child: _InlineArtifactFileLink(
                          link: ArtifactFileLink.fromPath(
                            file.path,
                            workspacePath,
                          ),
                          onShowArtifactInReview: onShowArtifactInReview,
                          onOpenArtifact: onOpenArtifact,
                        ),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: _green,
                          fontSize: 12,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: _red,
                          fontSize: 12,
                          fontWeight: FontWeight.w400,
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
        fontWeight: FontWeight.w400,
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
        fontWeight: FontWeight.w400,
      ),
    );
  }
}

class _ToolCallSection extends StatelessWidget {
  const _ToolCallSection({
    required this.tools,
    this.showHeader = true,
    this.onStopRunningTool,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final List<RuntimeTool> tools;
  final bool showHeader;
  final VoidCallback? onStopRunningTool;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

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
                      fontSize: _toolCallFontSize,
                      fontWeight: FontWeight.w400,
                      letterSpacing: 0,
                    ),
                  ),
                ),
                Text(
                  '${groups.length} steps',
                  style: const TextStyle(
                    color: _muted,
                    fontSize: _toolCallFontSize,
                  ),
                ),
              ],
            ),
          ),
        for (final group in groups)
          Padding(
            padding: const EdgeInsets.only(bottom: 4),
            child: SizedBox(
              width: double.infinity,
              child: group.exploring
                  ? _ToolActivityBlock(
                      tools: group.tools,
                      title: 'Exploring',
                      onStopRunningTool: onStopRunningTool,
                      workspacePath: workspacePath,
                      onShowArtifactInReview: onShowArtifactInReview,
                      onOpenArtifact: onOpenArtifact,
                    )
                  : group.activity
                      ? _ToolActivityBlock(
                          tools: group.tools,
                          title: 'Activity',
                          onStopRunningTool: onStopRunningTool,
                          workspacePath: workspacePath,
                          onShowArtifactInReview: onShowArtifactInReview,
                          onOpenArtifact: onOpenArtifact,
                        )
                      : _ToolRow(
                          tool: group.tools.first,
                          onStopRunningTool: onStopRunningTool,
                          workspacePath: workspacePath,
                          onShowArtifactInReview: onShowArtifactInReview,
                          onOpenArtifact: onOpenArtifact,
                        ),
            ),
          ),
      ],
    );
  }
}

class _ToolActivityBlock extends StatefulWidget {
  const _ToolActivityBlock({
    required this.tools,
    required this.title,
    this.onStopRunningTool,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final List<RuntimeTool> tools;
  final String title;
  final VoidCallback? onStopRunningTool;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_ToolActivityBlock> createState() => _ToolActivityBlockState();
}

class _ToolActivityBlockState extends State<_ToolActivityBlock> {
  static const _rowHeight = 30.0;
  static const _collapsedHeight = 114.0;

  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tools = widget.tools;
    final running = tools.where((tool) => tool.running).length;
    final failed = tools.where(toolLineFailed).length;
    final success = tools.isNotEmpty && running == 0 && failed == 0;
    final statusColor = failed > 0
        ? _red
        : running > 0
            ? _toolRunningText
            : _green;
    final titleColor = failed > 0
        ? _red
        : running > 0
            ? _text
            : _toolDoneText;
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
    final statusText = failed > 0
        ? 'failed'
        : running > 0
            ? 'running'
            : success
                ? 'success'
                : '';
    return InkWell(
      onTap: () {
        if (!overflows) {
          return;
        }
        setState(() {
          _expanded = !_expanded;
        });
      },
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: running > 0
              ? const Color(0x08f0d35a)
              : failed > 0
                  ? const Color(0x0fff6b8a)
                  : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _ToolGroupIcon(
                  tools: tools,
                  title: widget.title,
                  color: titleColor,
                ),
                const SizedBox(width: 7),
                running > 0
                    ? _RunningToolRevealText(
                        widget.title,
                        style: const TextStyle(
                          fontSize: _toolCallFontSize,
                          fontWeight: FontWeight.w400,
                          letterSpacing: 0,
                        ),
                      )
                    : Text(
                        widget.title,
                        style: TextStyle(
                          color: titleColor,
                          fontSize: _toolCallFontSize,
                          fontWeight: FontWeight.w400,
                          letterSpacing: 0,
                        ),
                      ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    metaParts.join(' · '),
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: _toolCallFontSize,
                    ),
                  ),
                ),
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
                if (statusText.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  _ToolStatusIndicator(
                    text: statusText,
                    success: success,
                    color: statusColor,
                  ),
                ],
                if (running > 0 && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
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
                              child: _ActivityToolLine(
                                tool: tool,
                                workspacePath: widget.workspacePath,
                                onShowArtifactInReview:
                                    widget.onShowArtifactInReview,
                                onOpenArtifact: widget.onOpenArtifact,
                              ),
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
  const _ActivityToolLine({
    required this.tool,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final failed = toolLineFailed(tool);
    final statusColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _green;
    final statusText = toolLineStatusText(tool);
    final success = toolLineSucceeded(tool);
    final titleColor = failed
        ? _red
        : tool.running
            ? _muted
            : _toolDoneText;
    final summary = buildToolLineSummary(tool);
    final artifactLink = summary.filePath.trim().isEmpty
        ? null
        : ArtifactFileLink.fromPath(summary.filePath, workspacePath);
    return Row(
      children: [
        _ToolIcon(
          tool: tool,
          color: titleColor,
          size: 15,
        ),
        const SizedBox(width: 7),
        Expanded(
          child: artifactLink != null && !tool.running
              ? _InlineArtifactFileLink(
                  link: artifactLink,
                  onShowArtifactInReview: onShowArtifactInReview,
                  onOpenArtifact: onOpenArtifact,
                  color: titleColor,
                  fontSize: _toolCallFontSize,
                )
              : tool.running
                  ? _RunningToolRevealText(
                      activityToolLabel(tool),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: _toolCallFontSize,
                        fontWeight: FontWeight.w400,
                        letterSpacing: 0,
                      ),
                    )
                  : Text(
                      activityToolLabel(tool),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: titleColor,
                        fontSize: _toolCallFontSize,
                        fontWeight: FontWeight.w400,
                        letterSpacing: 0,
                      ),
                    ),
        ),
        if (statusText.isNotEmpty || success) ...[
          const SizedBox(width: 8),
          _ToolStatusIndicator(
            text: statusText,
            success: success,
            color: statusColor,
          ),
        ],
      ],
    );
  }
}

class _RunningToolRevealText extends StatefulWidget {
  const _RunningToolRevealText(
    this.text, {
    required this.style,
    this.maxLines,
    this.overflow,
  });

  final String text;
  final TextStyle style;
  final int? maxLines;
  final TextOverflow? overflow;

  @override
  State<_RunningToolRevealText> createState() => _RunningToolRevealTextState();
}

class _RunningToolRevealTextState extends State<_RunningToolRevealText>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2500),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final effectiveStyle = widget.style.copyWith(
      color: Colors.white,
      fontWeight: widget.style.fontWeight ?? FontWeight.w400,
      letterSpacing: widget.style.letterSpacing ?? 0,
    );
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return ShaderMask(
          blendMode: BlendMode.srcIn,
          shaderCallback: (bounds) {
            final width = math.max(bounds.width, 1);
            final left = -width + (width * 2 * _controller.value);
            return const LinearGradient(
              begin: Alignment.centerLeft,
              end: Alignment.centerRight,
              colors: [
                Color(0xff999999),
                Colors.white,
                Color(0xff999999),
              ],
              stops: [0.2, 0.5, 0.8],
            ).createShader(Rect.fromLTWH(left, 0, width * 2, bounds.height));
          },
          child: child,
        );
      },
      child: Text(
        widget.text,
        maxLines: widget.maxLines,
        overflow: widget.overflow,
        style: effectiveStyle,
      ),
    );
  }
}

class _ToolRow extends StatefulWidget {
  const _ToolRow({
    required this.tool,
    this.onStopRunningTool,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final VoidCallback? onStopRunningTool;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_ToolRow> createState() => _ToolRowState();
}

class _ToolRowState extends State<_ToolRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tool = widget.tool;
    final summary = buildToolLineSummary(tool);
    final statusText = toolLineStatusText(tool);
    final secondaryMeta = toolLineSecondaryMeta(tool, summary);
    final failed = toolLineFailed(tool);
    final statusColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _green;
    final titleColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _toolDoneText;
    final success = toolLineSucceeded(tool);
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
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: tool.running
              ? const Color(0x0cf0d35a)
              : failed
                  ? const Color(0x10ff6b8a)
                  : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _ToolIcon(
                  tool: tool,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: tool.running
                      ? _RunningToolRevealText(
                          summary.title,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: _toolCallFontSize,
                            fontWeight: FontWeight.w400,
                            letterSpacing: 0,
                          ),
                        )
                      : Text(
                          summary.title,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: titleColor,
                            fontSize: _toolCallFontSize,
                            fontWeight: FontWeight.w400,
                            letterSpacing: 0,
                          ),
                        ),
                ),
                if (secondaryMeta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      secondaryMeta,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: _toolCallFontSize,
                      ),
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
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: _muted,
                  ),
                ],
                if (statusText.isNotEmpty || success) ...[
                  const SizedBox(width: 8),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 160),
                    child: _ToolStatusIndicator(
                      key: ValueKey('$success:$statusText'),
                      text: statusText,
                      success: success,
                      color: statusColor,
                    ),
                  ),
                ],
                if (tool.running && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
                ],
              ],
            ),
            if (_expanded) ...[
              const SizedBox(height: 8),
              _CompactToolDetail(
                tool: tool,
                summary: summary,
                workspacePath: widget.workspacePath,
                onShowArtifactInReview: widget.onShowArtifactInReview,
                onOpenArtifact: widget.onOpenArtifact,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ToolGroupIcon extends StatelessWidget {
  const _ToolGroupIcon({
    required this.tools,
    required this.title,
    required this.color,
  });

  final List<RuntimeTool> tools;
  final String title;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final icon = title.toLowerCase() == 'exploring'
        ? Icons.manage_search_outlined
        : tools.length == 1
            ? toolIcon(tools.first.name, tools.first.input)
            : Icons.auto_awesome_motion_outlined;
    return Tooltip(
      message: title,
      child: Icon(
        icon,
        size: 15,
        color: color,
      ),
    );
  }
}

class _ToolIcon extends StatelessWidget {
  const _ToolIcon({
    required this.tool,
    required this.color,
    this.size = 16,
  });

  final RuntimeTool tool;
  final Color color;
  final double size;

  @override
  Widget build(BuildContext context) {
    final label = simplifyToolName(tool.name);
    return Tooltip(
      message: label,
      child: Icon(
        toolIcon(tool.name, tool.input),
        size: size,
        color: color,
      ),
    );
  }
}

class _ToolStopButton extends StatelessWidget {
  const _ToolStopButton({required this.onStop});

  final VoidCallback onStop;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: 'Stop current turn',
      child: InkResponse(
        onTap: onStop,
        radius: 13,
        borderRadius: BorderRadius.circular(999),
        child: const SizedBox(
          width: 22,
          height: 22,
          child: Icon(
            Icons.stop_rounded,
            size: 14,
            color: _red,
          ),
        ),
      ),
    );
  }
}

class _ToolStatusIndicator extends StatelessWidget {
  const _ToolStatusIndicator({
    super.key,
    required this.text,
    required this.success,
    required this.color,
  });

  final String text;
  final bool success;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final label = success ? _successStatusMeta(text) : text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (success)
          const Tooltip(
            message: 'success',
            child: Icon(
              Icons.check_rounded,
              size: 15,
              color: _green,
            ),
          ),
        if (label.isNotEmpty) ...[
          if (success) const SizedBox(width: 4),
          !success && label == 'running'
              ? _RunningToolRevealText(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: _toolCallFontSize,
                    fontWeight: FontWeight.w400,
                    letterSpacing: 0,
                  ),
                )
              : Text(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: success ? _muted : color,
                    fontSize: _toolCallFontSize,
                    fontWeight: FontWeight.w400,
                    letterSpacing: 0,
                  ),
                ),
        ],
      ],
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
        fontSize: _toolCallFontSize,
        fontWeight: FontWeight.w400,
      ),
    );
  }
}

class _CompactToolDetail extends StatelessWidget {
  const _CompactToolDetail({
    required this.tool,
    required this.summary,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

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
                label: const Text(
                  'Full detail',
                  style: TextStyle(fontSize: _toolCallFontSize),
                ),
              ),
              const SizedBox(width: 8),
              TextButton.icon(
                onPressed: () => copyToolFullData(context, tool),
                icon: const Icon(Icons.copy, size: 14),
                label: const Text(
                  'Copy details',
                  style: TextStyle(fontSize: _toolCallFontSize),
                ),
              ),
              const Spacer(),
              if (summary.filePath.isNotEmpty)
                Flexible(
                  child: Align(
                    alignment: Alignment.centerRight,
                    child: _InlineArtifactFileLink(
                      link: ArtifactFileLink.fromPath(
                        summary.filePath,
                        workspacePath,
                      ),
                      onShowArtifactInReview: onShowArtifactInReview,
                      onOpenArtifact: onOpenArtifact,
                      fontSize: _toolCallFontSize,
                    ),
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
          fontSize: _toolCallFontSize,
          height: 1.25,
          fontFamily: 'monospace',
          fontWeight: added || removed ? FontWeight.w400 : FontWeight.w400,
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
                fontSize: _toolCallFontSize,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SelectableText(
              value,
              maxLines: 3,
              style: TextStyle(
                color: color,
                fontSize: _toolCallFontSize,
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
              fontWeight: FontWeight.w400,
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
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onOpenSettings,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.workspacePath,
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
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;
  final VoidCallback onOpenSettings;
  final Future<void> Function() onOpenPlugins;
  final Future<void> Function() onRefresh;
  final String workspacePath;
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
                const SizedBox(height: 18),
                _ProductBuilderSidebarSection(
                  workspacePath: workspacePath,
                  onInsertCommand: onInsertCommand,
                ),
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
                  Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    child: Row(
                      children: [
                        const Expanded(
                          child: Text(
                            'Project chat history',
                            style: TextStyle(color: _muted, fontSize: 12),
                          ),
                        ),
                        if (history.isNotEmpty)
                          Tooltip(
                            message: 'Archive project chat history',
                            child: IconButton(
                              visualDensity: VisualDensity.compact,
                              constraints: const BoxConstraints.tightFor(
                                  width: 28, height: 28),
                              padding: EdgeInsets.zero,
                              onPressed: onArchiveAllHistory,
                              icon: const Icon(Icons.archive_outlined,
                                  size: 16, color: _muted),
                            ),
                          ),
                      ],
                    ),
                  ),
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
                      _ProjectHistoryRow(
                        item: item,
                        onTap: onOpenHistory,
                        onArchive: onArchiveHistory,
                      ),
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
                  style: TextStyle(color: _text, fontWeight: FontWeight.w400),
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
    required this.onSaveRawSettings,
  });

  final RuntimeSettings? settings;
  final String permissionMode;
  final Future<RuntimeSettings?> Function() onReload;
  final Future<void> Function(String, String) onSaveRawSettings;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  final Map<String, TextEditingController> _fieldControllers = {};
  final Map<String, Map<String, dynamic>> _settingsForms = {};
  final Map<String, String> _settingsPaths = {};
  String _settingsScope = _settingsScopeUser;
  bool _saving = false;
  String? _error;

  Map<String, dynamic> get _settingsForm =>
      _settingsForms.putIfAbsent(_settingsScope, () => <String, dynamic>{});

  set _settingsForm(Map<String, dynamic> value) {
    _settingsForms[_settingsScope] = value;
  }

  String get _settingsPath => _settingsPaths[_settingsScope] ?? '';

  @override
  void initState() {
    super.initState();
    _replaceSettingsForm(widget.settings);
  }

  @override
  void dispose() {
    _disposeFieldControllers();
    super.dispose();
  }

  void _replaceSettingsForm(RuntimeSettings? settings) {
    _disposeFieldControllers();
    _settingsPaths
      ..clear()
      ..[_settingsScopeUser] = settings?.userSettingsPath.trim() ?? ''
      ..[_settingsScopeProject] = settings?.projectSettingsPath.trim() ??
          settings?.settingsPath.trim() ??
          '';
    _settingsForms
      ..clear()
      ..[_settingsScopeUser] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeUser,
      )
      ..[_settingsScopeProject] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeProject,
      );
    if (_settingsScope != _settingsScopeUser &&
        _settingsScope != _settingsScopeProject) {
      _settingsScope = _settingsScopeUser;
    }
  }

  void _disposeFieldControllers() {
    for (final controller in _fieldControllers.values) {
      controller.dispose();
    }
    _fieldControllers.clear();
  }

  TextEditingController _controllerFor(List<Object> path, Object? value) {
    final key = _settingsControllerKey(path);
    return _fieldControllers.putIfAbsent(
      key,
      () => TextEditingController(text: value?.toString() ?? ''),
    );
  }

  dynamic _valueAtPath(List<Object> path) {
    dynamic current = _settingsForm;
    for (final segment in path) {
      if (segment is String && current is Map<String, dynamic>) {
        current = current[segment];
      } else if (segment is int &&
          current is List &&
          segment < current.length) {
        current = current[segment];
      } else {
        return null;
      }
    }
    return current;
  }

  void _setValueAtPath(List<Object> path, dynamic value) {
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    if (last is String && parent is Map<String, dynamic>) {
      parent[last] = value;
    } else if (last is int && parent is List && last < parent.length) {
      parent[last] = value;
    }
  }

  Map<String, dynamic>? _collectSettingsForm() {
    try {
      final collected = _collectSettingsValue(_settingsForm, const []);
      if (collected is! Map<String, dynamic>) {
        throw const FormatException('settings must be a JSON object');
      }
      setState(() {
        _settingsForm = collected;
        _error = null;
      });
      return collected;
    } catch (error) {
      setState(() {
        _error = error.toString();
      });
      return null;
    }
  }

  dynamic _collectSettingsValue(dynamic value, List<Object> path) {
    if (value is Map<String, dynamic>) {
      return <String, dynamic>{
        for (final entry in value.entries)
          entry.key: _collectSettingsValue(entry.value, [...path, entry.key]),
      };
    }
    if (value is List) {
      return [
        for (var index = 0; index < value.length; index++)
          _collectSettingsValue(value[index], [...path, index]),
      ];
    }
    if (value is bool) return value;
    final controller = _fieldControllers[_settingsControllerKey(path)];
    if (value is num) {
      final raw = controller?.text.trim() ?? '$value';
      if (raw.isEmpty) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      if (value is int) {
        final parsed = int.tryParse(raw);
        if (parsed == null) {
          throw FormatException(
              '${_settingsPathLabel(path)} must be an integer');
        }
        return parsed;
      }
      final parsed = double.tryParse(raw);
      if (parsed == null) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      return parsed;
    }
    return controller?.text ?? (value?.toString() ?? '');
  }

  bool _materializeForStructureEdit() {
    final collected = _collectSettingsForm();
    if (collected == null) return false;
    _disposeFieldControllers();
    _settingsForm = collected;
    return true;
  }

  Future<void> _saveSettingsForm() async {
    final collected = _collectSettingsForm();
    if (collected == null) return;
    final formatted = const JsonEncoder.withIndent('  ').convert(collected);
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget.onSaveRawSettings(_settingsScope, '$formatted\n');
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

  Future<void> _reloadSettings() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final settings = await widget.onReload();
      if (!mounted) return;
      if (settings == null) {
        setState(() {
          _error = 'Settings reload failed.';
        });
        return;
      }
      setState(() {
        _replaceSettingsForm(settings);
      });
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  void _switchSettingsScope(String scope) {
    final next = scope.trim();
    if (next == _settingsScope || next.isEmpty) {
      return;
    }
    final collected = _collectSettingsForm();
    if (collected == null) {
      return;
    }
    _settingsForms[_settingsScope] = collected;
    _disposeFieldControllers();
    setState(() {
      _settingsScope = next;
      _error = null;
    });
  }

  Future<void> _showAddObjectFieldDialog(List<Object> objectPath) async {
    final result = await _showSettingsValueDialog(title: 'Add setting');
    if (result == null || !mounted) return;
    if (!_materializeForStructureEdit()) return;
    final object = _valueAtPath(objectPath);
    if (object is! Map<String, dynamic>) return;
    if (object.containsKey(result.key)) {
      setState(() {
        _error = '${result.key} already exists.';
      });
      return;
    }
    setState(() {
      object[result.key] = result.value;
      _error = null;
    });
  }

  Future<_SettingsAddedValue?> _showSettingsValueDialog({
    required String title,
  }) {
    final keyController = TextEditingController();
    final valueController = TextEditingController();
    var type = _SettingsValueType.string;
    var boolValue = false;
    return showDialog<_SettingsAddedValue>(
      context: context,
      builder: (context) => StatefulBuilder(
        builder: (context, setLocalState) {
          return AlertDialog(
            backgroundColor: _surface,
            title: Text(title, style: const TextStyle(color: _text)),
            content: SizedBox(
              width: 420,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: keyController,
                    style: const TextStyle(color: _text),
                    decoration: const InputDecoration(
                      labelText: 'Key',
                      labelStyle: TextStyle(color: _muted),
                    ),
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<_SettingsValueType>(
                    dropdownColor: _surface,
                    initialValue: type,
                    decoration: const InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: _muted),
                    ),
                    items: const [
                      DropdownMenuItem(
                          value: _SettingsValueType.string,
                          child: Text('Text')),
                      DropdownMenuItem(
                          value: _SettingsValueType.number,
                          child: Text('Number')),
                      DropdownMenuItem(
                          value: _SettingsValueType.boolean,
                          child: Text('Boolean')),
                      DropdownMenuItem(
                          value: _SettingsValueType.object,
                          child: Text('Object')),
                      DropdownMenuItem(
                          value: _SettingsValueType.list, child: Text('List')),
                    ],
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() {
                        type = value;
                      });
                    },
                  ),
                  const SizedBox(height: 12),
                  if (type == _SettingsValueType.boolean)
                    SwitchListTile(
                      value: boolValue,
                      activeThumbColor: _yellow,
                      onChanged: (value) {
                        setLocalState(() {
                          boolValue = value;
                        });
                      },
                      title:
                          const Text('Enabled', style: TextStyle(color: _text)),
                    )
                  else if (type == _SettingsValueType.string ||
                      type == _SettingsValueType.number)
                    TextField(
                      controller: valueController,
                      keyboardType: type == _SettingsValueType.number
                          ? const TextInputType.numberWithOptions(
                              decimal: true, signed: false)
                          : TextInputType.text,
                      style: const TextStyle(color: _text),
                      decoration: const InputDecoration(
                        labelText: 'Value',
                        labelStyle: TextStyle(color: _muted),
                      ),
                    ),
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
                onPressed: () {
                  final key = keyController.text.trim();
                  if (key.isEmpty) return;
                  dynamic value;
                  switch (type) {
                    case _SettingsValueType.string:
                      value = valueController.text;
                      break;
                    case _SettingsValueType.number:
                      final raw = valueController.text.trim();
                      value = int.tryParse(raw) ?? double.tryParse(raw);
                      if (value == null) return;
                      break;
                    case _SettingsValueType.boolean:
                      value = boolValue;
                      break;
                    case _SettingsValueType.object:
                      value = <String, dynamic>{};
                      break;
                    case _SettingsValueType.list:
                      value = <dynamic>[];
                      break;
                  }
                  Navigator.of(context)
                      .pop(_SettingsAddedValue(key: key, value: value));
                },
                child: const Text('Add'),
              ),
            ],
          );
        },
      ),
    ).whenComplete(() {
      keyController.dispose();
      valueController.dispose();
    });
  }

  void _removeValue(List<Object> path) {
    if (!_materializeForStructureEdit()) return;
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    setState(() {
      if (last is String && parent is Map<String, dynamic>) {
        parent.remove(last);
      } else if (last is int && parent is List && last < parent.length) {
        parent.removeAt(last);
      }
      _error = null;
    });
  }

  void _addListItem(List<Object> listPath) {
    if (!_materializeForStructureEdit()) return;
    final list = _valueAtPath(listPath);
    if (list is! List) return;
    setState(() {
      list.add(_defaultListItemValue(list));
      _error = null;
    });
  }

  dynamic _defaultListItemValue(List<dynamic> list) {
    if (list.isEmpty) return '';
    final first = list.first;
    if (first is bool) return false;
    if (first is int) return 0;
    if (first is double) return 0.0;
    if (first is Map<String, dynamic>) return <String, dynamic>{};
    if (first is List) return <dynamic>[];
    return '';
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('TasteCode settings', style: TextStyle(color: _text)),
      content: SizedBox(
        width: 760,
        height: 660,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _SettingsScopeChip(
                  label: 'User',
                  path: widget.settings?.userSettingsPath ?? '',
                  selected: _settingsScope == _settingsScopeUser,
                  onSelected: _saving
                      ? null
                      : () => _switchSettingsScope(_settingsScopeUser),
                ),
                const SizedBox(width: 8),
                _SettingsScopeChip(
                  label: 'Project',
                  path: widget.settings?.projectSettingsPath ??
                      widget.settings?.settingsPath ??
                      '',
                  selected: _settingsScope == _settingsScopeProject,
                  onSelected: _saving
                      ? null
                      : () => _switchSettingsScope(_settingsScopeProject),
                ),
              ],
            ),
            const SizedBox(height: 10),
            if (_settingsPath.isNotEmpty) ...[
              SelectableText(
                _settingsPath,
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
              const SizedBox(height: 10),
            ],
            Expanded(
              child: Scrollbar(
                child: ListView(
                  children: [
                    for (final entry in _settingsForm.entries)
                      _buildSettingsValue(
                        entry.key,
                        entry.value,
                        [entry.key],
                        depth: 0,
                        removable: false,
                      ),
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        onPressed: _saving
                            ? null
                            : () => _showAddObjectFieldDialog(const []),
                        icon: const Icon(Icons.add, size: 16),
                        label: const Text('Add top-level setting'),
                      ),
                    ),
                  ],
                ),
              ),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Text(_error!, style: const TextStyle(color: _red, fontSize: 12)),
            ],
            const SizedBox(height: 8),
            Text(
              _settingsScope == _settingsScopeUser
                  ? 'Edits are saved to the user settings file. Provider/model defaults in ~/.tastecode/settings.json apply after restarting the runtime.'
                  : 'Edits are saved to the project settings file. Project settings can override user settings for this workspace.',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
            onPressed: _saving ? null : _reloadSettings,
            child: const Text('Reload')),
        TextButton(
            onPressed: _saving ? null : () => Navigator.of(context).pop(),
            child: const Text('Cancel')),
        FilledButton(
            onPressed: _saving ? null : _saveSettingsForm,
            child: Text(_saving ? 'Saving…' : 'Save settings')),
      ],
    );
  }

  Widget _buildSettingsValue(
    String label,
    dynamic value,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    if (value is Map<String, dynamic>) {
      return _buildSettingsObject(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is List) {
      return _buildSettingsList(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is bool) {
      return _buildBoolSetting(label, value, path, removable: removable);
    }
    if (_settingsPathLabel(path) == 'permissionMode') {
      return _buildPermissionModeSetting(
        label,
        value?.toString() ?? '',
        path,
        removable: removable,
      );
    }
    return _buildTextSetting(label, value, path, removable: removable);
  }

  Widget _buildSettingsObject(
    String label,
    Map<String, dynamic> object,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: EdgeInsets.only(bottom: depth == 0 ? 12 : 8),
      decoration: BoxDecoration(
        color: depth == 0 ? _softGrey.withValues(alpha: 0.62) : _surface,
        border: Border.all(color: _line.withValues(alpha: 0.7)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          initiallyExpanded: depth < 1,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: _muted,
          collapsedIconColor: _muted,
          title: Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: const TextStyle(
                    color: _text,
                    fontSize: 13,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
              const Text('object',
                  style: TextStyle(color: _muted, fontSize: 11)),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: _muted),
                ),
            ],
          ),
          children: [
            if (object.isEmpty)
              const Align(
                alignment: Alignment.centerLeft,
                child: Padding(
                  padding: EdgeInsets.only(bottom: 8),
                  child: Text('No settings yet.',
                      style: TextStyle(color: _muted, fontSize: 12)),
                ),
              ),
            for (final entry in object.entries)
              _buildSettingsValue(
                entry.key,
                entry.value,
                [...path, entry.key],
                depth: depth + 1,
                removable: true,
              ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed:
                    _saving ? null : () => _showAddObjectFieldDialog(path),
                icon: const Icon(Icons.add, size: 15),
                label: const Text('Add field'),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSettingsList(
    String label,
    List<dynamic> list,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: depth == 0 ? 0.55 : 0.25),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: const TextStyle(
                    color: _text,
                    fontSize: 13,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
              const Text('list', style: TextStyle(color: _muted, fontSize: 11)),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: _muted),
                ),
            ],
          ),
          if (list.isEmpty)
            const Padding(
              padding: EdgeInsets.only(bottom: 6),
              child: Text('No items.', style: TextStyle(color: _muted)),
            ),
          for (var index = 0; index < list.length; index++)
            Padding(
              padding: const EdgeInsets.only(bottom: 7),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 28,
                    child: Padding(
                      padding: const EdgeInsets.only(top: 12),
                      child: Text(
                        '${index + 1}',
                        style: const TextStyle(color: _muted, fontSize: 11),
                      ),
                    ),
                  ),
                  Expanded(
                    child: _buildSettingsValue(
                      'item',
                      list[index],
                      [...path, index],
                      depth: depth + 1,
                      removable: false,
                    ),
                  ),
                  IconButton(
                    tooltip: 'Remove item',
                    onPressed: () => _removeValue([...path, index]),
                    icon: const Icon(Icons.close, color: _muted, size: 15),
                  ),
                ],
              ),
            ),
          TextButton.icon(
            onPressed: _saving ? null : () => _addListItem(path),
            icon: const Icon(Icons.add, size: 15),
            label: const Text('Add item'),
          ),
        ],
      ),
    );
  }

  Widget _buildTextSetting(
    String label,
    dynamic value,
    List<Object> path, {
    required bool removable,
  }) {
    final isNumber = value is num;
    return _SettingsFormTextField(
      label: _settingsFieldTitle(label),
      controller: _controllerFor(path, value),
      keyboardType: isNumber
          ? const TextInputType.numberWithOptions(decimal: true, signed: false)
          : TextInputType.text,
      meta: isNumber ? 'number' : 'text',
      removable: removable,
      onRemove: () => _removeValue(path),
    );
  }

  Widget _buildPermissionModeSetting(
    String label,
    String value,
    List<Object> path, {
    required bool removable,
  }) {
    final normalized = normalizePermissionMode(value);
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Text(
              _settingsFieldTitle(label),
              style: const TextStyle(color: _text, fontSize: 13),
            ),
          ),
          Expanded(
            flex: 3,
            child: DropdownButtonFormField<String>(
              dropdownColor: _surface,
              initialValue: permissionModeOptions.contains(normalized)
                  ? normalized
                  : _permissionModeDangerFullAccess,
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
              items: [
                for (final option in permissionModeOptions)
                  DropdownMenuItem(
                    value: option,
                    child: Text(permissionModeLabel(option),
                        style: const TextStyle(color: _text)),
                  ),
              ],
              onChanged: (next) {
                if (next == null) return;
                setState(() {
                  _setValueAtPath(path, next);
                });
              },
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove ${_settingsPathLabel(path)}',
              onPressed: () => _removeValue(path),
              icon: const Icon(Icons.close, color: _muted, size: 15),
            ),
        ],
      ),
    );
  }

  Widget _buildBoolSetting(
    String label,
    bool value,
    List<Object> path, {
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: SwitchListTile(
        dense: true,
        value: value,
        activeThumbColor: _yellow,
        onChanged: (next) {
          setState(() {
            _setValueAtPath(path, next);
          });
        },
        title: Text(
          _settingsFieldTitle(label),
          style: const TextStyle(color: _text, fontSize: 13),
        ),
        subtitle: Text(
          _settingsPathLabel(path),
          style: const TextStyle(color: _muted, fontSize: 11),
        ),
        secondary: removable
            ? IconButton(
                tooltip: 'Remove ${_settingsPathLabel(path)}',
                onPressed: () => _removeValue(path),
                icon: const Icon(Icons.close, color: _muted, size: 15),
              )
            : null,
      ),
    );
  }
}

class _SettingsFormTextField extends StatelessWidget {
  const _SettingsFormTextField({
    required this.label,
    required this.controller,
    required this.keyboardType,
    required this.meta,
    required this.removable,
    required this.onRemove,
  });

  final String label;
  final TextEditingController controller;
  final TextInputType keyboardType;
  final String meta;
  final bool removable;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: const TextStyle(color: _text, fontSize: 13)),
                Text(meta, style: const TextStyle(color: _muted, fontSize: 10)),
              ],
            ),
          ),
          Expanded(
            flex: 3,
            child: TextField(
              controller: controller,
              keyboardType: keyboardType,
              style: const TextStyle(color: _text, fontSize: 13),
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove setting',
              onPressed: onRemove,
              icon: const Icon(Icons.close, color: _muted, size: 15),
            ),
        ],
      ),
    );
  }
}

class _SettingsScopeChip extends StatelessWidget {
  const _SettingsScopeChip({
    required this.label,
    required this.path,
    required this.selected,
    required this.onSelected,
  });

  final String label;
  final String path;
  final bool selected;
  final VoidCallback? onSelected;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: path.trim().isEmpty ? label : path,
      child: ChoiceChip(
        label: Text(label),
        selected: selected,
        onSelected: onSelected == null ? null : (_) => onSelected!(),
        selectedColor: _yellow.withValues(alpha: 0.18),
        backgroundColor: _softGrey,
        labelStyle: TextStyle(
          color: selected ? _yellow : _text,
          fontWeight: FontWeight.w400,
        ),
        side: BorderSide(
          color: selected ? _yellow.withValues(alpha: 0.55) : _line,
        ),
      ),
    );
  }
}

const _settingsScopeUser = 'user';
const _settingsScopeProject = 'project';

enum _SettingsValueType { string, number, boolean, object, list }

class _SettingsAddedValue {
  const _SettingsAddedValue({required this.key, required this.value});

  final String key;
  final dynamic value;
}

Map<String, dynamic> _settingsMapFromSettings(
  RuntimeSettings? settings,
  String permissionMode, {
  String scope = _settingsScopeProject,
}) {
  final raw = scope == _settingsScopeUser
      ? settings?.userRawJson.trim() ?? ''
      : (settings?.projectRawJson.trim().isNotEmpty == true
          ? settings!.projectRawJson.trim()
          : settings?.rawJson.trim() ?? '');
  if (raw.isNotEmpty) {
    try {
      final decoded = jsonDecode(raw);
      final normalized = _normalizeSettingsValue(decoded);
      if (normalized is Map<String, dynamic>) {
        return normalized;
      }
    } catch (_) {
      // Fall back to structured fields below when older runtimes send invalid raw data.
    }
  }
  return <String, dynamic>{
    'permissionMode': normalizePermissionMode(permissionMode),
    'webUI': (settings?.webUI ?? WebUISettings.defaults()).toJson(),
  };
}

dynamic _normalizeSettingsValue(dynamic value) {
  if (value is Map) {
    return <String, dynamic>{
      for (final entry in value.entries)
        entry.key.toString(): _normalizeSettingsValue(entry.value),
    };
  }
  if (value is List) {
    return [for (final item in value) _normalizeSettingsValue(item)];
  }
  return value;
}

String _settingsControllerKey(List<Object> path) => jsonEncode(path);

String _settingsPathLabel(List<Object> path) {
  final parts = <String>[];
  for (final segment in path) {
    if (segment is int) {
      if (parts.isEmpty) {
        parts.add('[$segment]');
      } else {
        parts[parts.length - 1] = '${parts.last}[$segment]';
      }
    } else {
      parts.add(segment.toString());
    }
  }
  return parts.join('.');
}

String _settingsFieldTitle(String key) {
  final spaced = key
      .replaceAll('_', ' ')
      .replaceAllMapped(RegExp(r'([a-z0-9])([A-Z])'),
          (match) => '${match.group(1)} ${match.group(2)}')
      .trim();
  if (spaced.isEmpty) return key;
  return spaced[0].toUpperCase() + spaced.substring(1);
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

class _ProductBuilderSidebarSection extends StatelessWidget {
  const _ProductBuilderSidebarSection({
    required this.workspacePath,
    required this.onInsertCommand,
  });

  final String workspacePath;
  final ValueChanged<String> onInsertCommand;

  @override
  Widget build(BuildContext context) {
    final commands = [
      (
        'New Product',
        gsdNewProductCommand(
          idea: 'Build a useful product from this workspace',
          productType: GsdProductType.notSure,
          depth: GsdBuildDepth.mvp,
          workspacePath: workspacePath,
        ),
      ),
      ('Current Roadmap', gsdProductBuilderPrompt('roadmap')),
      ('Build Session', gsdProductBuilderPrompt('continue')),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Padding(
          padding: EdgeInsets.symmetric(horizontal: 6, vertical: 2),
          child: Text(
            'Product Builder',
            style: TextStyle(color: _muted, fontSize: 12),
          ),
        ),
        const SizedBox(height: 4),
        for (final command in commands)
          InkWell(
            borderRadius: BorderRadius.circular(8),
            onTap: () => onInsertCommand(command.$2),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 6),
              child: Row(
                children: [
                  const Icon(Icons.route_outlined, size: 15, color: _muted),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      command.$1,
                      style: const TextStyle(
                        color: _text,
                        fontSize: 12,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                  ),
                ],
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
                          fontWeight: FontWeight.w400,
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
          fontWeight: FontWeight.w400,
        ),
      ),
    );
  }
}

class _ProjectHistoryRow extends StatelessWidget {
  const _ProjectHistoryRow({
    required this.item,
    required this.onTap,
    required this.onArchive,
  });

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onArchive;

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
            const SizedBox(width: 4),
            Tooltip(
              message: item.running ? 'Chat is running' : 'Archive chat',
              child: IconButton(
                visualDensity: VisualDensity.compact,
                constraints:
                    const BoxConstraints.tightFor(width: 28, height: 28),
                padding: EdgeInsets.zero,
                onPressed: item.running ? null : () => onArchive(item),
                icon: Icon(
                  Icons.archive_outlined,
                  size: 15,
                  color: item.running ? _line : _muted,
                ),
              ),
            ),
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
    required this.latestTurnSummary,
    required this.selectedArtifactPath,
    required this.mode,
    required this.onModeChanged,
    required this.onRefresh,
  });

  final RuntimeDiff? diff;
  final List<TodoListItem> todos;
  final TurnToolSummary? latestTurnSummary;
  final String selectedArtifactPath;
  final ReviewPanelMode mode;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final totals = _diffTotals(diff);
    final reviewSummary = latestTurnSummary;
    final hasReviewSummaryChanges = reviewSummary?.hasChanges ?? false;
    final reviewTotals = reviewSummary == null
        ? const _DiffTotals(files: 0, added: 0, removed: 0)
        : _DiffTotals(
            files: reviewSummary.changedFiles.length,
            added: reviewSummary.added,
            removed: reviewSummary.removed,
          );
    final headerTotals = mode == ReviewPanelMode.review
        ? (hasReviewSummaryChanges ? reviewTotals : totals)
        : totals;
    final todoProgress = buildTodoProgress(todos);
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(left: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 16, 14, 12),
            child: Column(
              children: [
                Row(
                  children: [
                    const Icon(
                      Icons.segment_outlined,
                      size: 20,
                      color: _muted,
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: Row(
                          children: [
                            _ReviewModeTab(
                              label: 'Todos',
                              icon: Icons.task_alt,
                              selected: mode == ReviewPanelMode.todos,
                              onTap: () => onModeChanged(ReviewPanelMode.todos),
                            ),
                            const SizedBox(width: 8),
                            _ReviewModeTab(
                              label: 'Review',
                              icon: Icons.fact_check_outlined,
                              selected: mode == ReviewPanelMode.review,
                              onTap: () =>
                                  onModeChanged(ReviewPanelMode.review),
                            ),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    IconButton(
                      tooltip: 'Refresh diff',
                      onPressed: onRefresh,
                      icon: const Icon(Icons.refresh, size: 18, color: _muted),
                    ),
                    const Padding(
                      padding: EdgeInsets.symmetric(horizontal: 8),
                      child: Icon(
                        Icons.open_in_full,
                        size: 17,
                        color: Color(0xff6f7787),
                      ),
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
                        'Latest turn',
                        style: TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w400,
                          fontSize: 14,
                        ),
                      ),
                      const Icon(Icons.expand_more, size: 16, color: _muted),
                      const Spacer(),
                      const Icon(Icons.more_horiz, size: 18, color: _muted),
                      const SizedBox(width: 12),
                      Text(
                        '${headerTotals.files} files',
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${headerTotals.added}',
                        style: const TextStyle(
                            color: _green, fontWeight: FontWeight.w400),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        '-${headerTotals.removed}',
                        style: const TextStyle(
                            color: _red, fontWeight: FontWeight.w400),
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
                : _LatestTurnReviewView(
                    summary: reviewSummary,
                    diff: diff,
                    selectedArtifactPath: selectedArtifactPath,
                    onRefresh: onRefresh,
                  ),
          ),
        ],
      ),
    );
  }
}

enum ReviewPanelMode { todos, review }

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
            fontWeight: FontWeight.w400,
            fontSize: 14,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: FontWeight.w400,
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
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
                    fontWeight: FontWeight.w400,
                    fontSize: 12,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: 12,
                  fontWeight: FontWeight.w400,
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
                        ? FontWeight.w400
                        : FontWeight.w400,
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
                      fontWeight: FontWeight.w400,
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
      borderRadius: BorderRadius.circular(11),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
        decoration: BoxDecoration(
          color: selected ? const Color(0xff242426) : Colors.transparent,
          borderRadius: BorderRadius.circular(11),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _text : _muted),
            const SizedBox(width: 6),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontWeight: selected ? FontWeight.w400 : FontWeight.w400,
                fontSize: 13,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _LatestTurnReviewView extends StatelessWidget {
  const _LatestTurnReviewView({
    required this.summary,
    required this.diff,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final TurnToolSummary? summary;
  final RuntimeDiff? diff;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final current = summary;
    final turnDiffText = current?.rawDiff.trim() ?? '';
    final currentDiff = turnDiffText.isNotEmpty
        ? RuntimeDiff(
            diff: turnDiffText,
            hasChanges: true,
            truncated: false,
            error: '',
          )
        : diff;
    final diffFiles = parseReviewDiffFiles(currentDiff?.diff ?? '');
    if (currentDiff != null && diffFiles.isNotEmpty) {
      return _DiffCodeReviewView(
        diff: currentDiff,
        fallbackFiles: current?.changedFiles ?? const [],
        emptyLabel: 'No file changes in the latest turn.',
        showFullFileNotice: true,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }
    if (current == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No assistant turn yet.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    if (!current.hasChanges) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No file changes in the latest turn.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        if (selectedArtifactPath.trim().isNotEmpty)
          _SelectedArtifactNotice(path: selectedArtifactPath),
        for (final file in orderDiffSummariesBySelection(
          current.changedFiles,
          selectedArtifactPath,
        ))
          _DiffFileCard(
            file: file,
            selected: artifactPathMatchesDiff(selectedArtifactPath, file.path),
          ),
      ],
    );
  }
}

class _DiffCodeReviewView extends StatelessWidget {
  const _DiffCodeReviewView({
    required this.diff,
    required this.fallbackFiles,
    required this.emptyLabel,
    required this.showFullFileNotice,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final RuntimeDiff diff;
  final List<DiffFileSummary> fallbackFiles;
  final String emptyLabel;
  final bool showFullFileNotice;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final files = parseReviewDiffFiles(diff.diff);
    final orderedFiles = orderReviewDiffFilesBySelection(
      files,
      selectedArtifactPath,
    );
    final orderedFallbackFiles = orderDiffSummariesBySelection(
      fallbackFiles,
      selectedArtifactPath,
    );
    final selectedHasMatch = selectedArtifactPath.trim().isNotEmpty &&
        (files.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)) ||
            fallbackFiles.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)));
    if (files.isEmpty && fallbackFiles.isEmpty) {
      return Center(
        child: Text(emptyLabel, style: const TextStyle(color: _muted)),
      );
    }
    return Scrollbar(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (selectedArtifactPath.trim().isNotEmpty)
            _SelectedArtifactNotice(
              path: selectedArtifactPath,
              matched: selectedHasMatch,
            ),
          if (diff.truncated || diff.error.trim().isNotEmpty)
            Container(
              margin: const EdgeInsets.only(bottom: 14),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: const Color(0x22ff6b8a),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: const Color(0x55ff6b8a)),
              ),
              child: Text(
                diff.error.trim().isNotEmpty
                    ? diff.error
                    : 'Diff output was truncated.',
                style: const TextStyle(color: _red, fontSize: 12),
              ),
            ),
          if (orderedFiles.isNotEmpty)
            for (final file in orderedFiles)
              _DiffCodeFileView(
                file: file,
                showFullFileNotice: showFullFileNotice,
                selected:
                    artifactPathMatchesDiff(selectedArtifactPath, file.path),
                onRefresh: onRefresh,
              )
          else
            for (final file in orderedFallbackFiles)
              _DiffFileCard(
                file: file,
                selected: artifactPathMatchesDiff(
                  selectedArtifactPath,
                  file.path,
                ),
              ),
        ],
      ),
    );
  }
}

class _SelectedArtifactNotice extends StatelessWidget {
  const _SelectedArtifactNotice({
    required this.path,
    this.matched = true,
  });

  final String path;
  final bool matched;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x123b82f6),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x383b82f6)),
      ),
      child: Row(
        children: [
          Icon(
            matched ? Icons.visibility_outlined : Icons.info_outline,
            size: 15,
            color: matched ? _blue : _muted,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              matched ? 'Reviewing $path' : 'No diff found for $path',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: matched ? _blue : _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffCodeFileView extends StatefulWidget {
  const _DiffCodeFileView({
    required this.file,
    required this.showFullFileNotice,
    required this.selected,
    required this.onRefresh,
  });

  final ReviewDiffFile file;
  final bool showFullFileNotice;
  final bool selected;
  final Future<void> Function() onRefresh;

  @override
  State<_DiffCodeFileView> createState() => _DiffCodeFileViewState();
}

class _DiffCodeFileViewState extends State<_DiffCodeFileView> {
  var _expanded = true;

  @override
  Widget build(BuildContext context) {
    final file = widget.file;
    return Padding(
      padding: const EdgeInsets.only(bottom: 22),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: widget.selected ? const Color(0x0f3b82f6) : Colors.transparent,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color:
                widget.selected ? const Color(0x663b82f6) : Colors.transparent,
          ),
        ),
        child: Padding(
          padding: EdgeInsets.all(widget.selected ? 8 : 0),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              InkWell(
                borderRadius: BorderRadius.circular(8),
                onTap: () => setState(() => _expanded = !_expanded),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(vertical: 5, horizontal: 2),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          file.path,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: widget.selected ? _blue : _text,
                            fontSize: 13,
                            fontWeight: FontWeight.w400,
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: Color(0xff35df8c),
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: Color(0xffff4f61),
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Icon(
                        _expanded
                            ? Icons.keyboard_arrow_up
                            : Icons.keyboard_arrow_down,
                        color: _muted,
                        size: 18,
                      ),
                    ],
                  ),
                ),
              ),
              if (_expanded) ...[
                if (widget.showFullFileNotice) ...[
                  const SizedBox(height: 10),
                  _DiffFullFileNotice(onRefresh: widget.onRefresh),
                ],
                const SizedBox(height: 9),
                _DiffCodeBlock(lines: file.lines),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _DiffFullFileNotice extends StatelessWidget {
  const _DiffFullFileNotice({required this.onRefresh});

  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Expanded(
          child: Text(
            'Full file content failed to load',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: _muted,
              fontSize: 13,
              fontWeight: FontWeight.w400,
            ),
          ),
        ),
        const SizedBox(width: 10),
        InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: onRefresh,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            decoration: BoxDecoration(
              color: const Color(0xff242426),
              borderRadius: BorderRadius.circular(18),
              border: Border.all(color: const Color(0xff3a3a3d)),
            ),
            child: const Text(
              'Retry',
              style: TextStyle(
                color: _text,
                fontSize: 13,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _DiffCodeBlock extends StatelessWidget {
  const _DiffCodeBlock({required this.lines});

  final List<ReviewDiffLine> lines;

  @override
  Widget build(BuildContext context) {
    final preferredWidth = _diffCodePreferredWidth(lines);
    final gutterWidth = _diffLineNumberGutterWidth(lines);
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth > preferredWidth
            ? constraints.maxWidth
            : preferredWidth;
        return SizedBox(
          width: double.infinity,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: const Color(0xff141414),
              borderRadius: BorderRadius.circular(7),
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(7),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: SizedBox(
                  width: width,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      for (final line in lines)
                        _DiffCodeLineView(
                          line: line,
                          gutterWidth: gutterWidth,
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

class _DiffCodeLineView extends StatelessWidget {
  const _DiffCodeLineView({
    required this.line,
    required this.gutterWidth,
  });

  final ReviewDiffLine line;
  final double gutterWidth;

  @override
  Widget build(BuildContext context) {
    if (line.kind == ReviewDiffLineKind.collapsed) {
      return Container(
        margin: const EdgeInsets.symmetric(vertical: 6),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: const Color(0xff1d2025),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text(
          line.text,
          style: const TextStyle(
            color: _muted,
            fontSize: 12,
            fontWeight: FontWeight.w400,
          ),
        ),
      );
    }

    final added = line.kind == ReviewDiffLineKind.added;
    final removed = line.kind == ReviewDiffLineKind.removed;
    final number = added
        ? line.newNumber
        : removed
            ? line.oldNumber
            : line.newNumber ?? line.oldNumber;
    final foreground = added
        ? const Color(0xff39e58b)
        : removed
            ? const Color(0xffff4f61)
            : _muted;
    final rowColor = added
        ? const Color(0x3018a058)
        : removed
            ? const Color(0x30ef4444)
            : Colors.transparent;
    final gutterColor = added
        ? const Color(0x3318a058)
        : removed
            ? const Color(0x33ef4444)
            : const Color(0xff141414);
    final stripeColor = added
        ? const Color(0xff35df8c)
        : removed
            ? const Color(0xffff4f61)
            : Colors.transparent;

    return Container(
      constraints: const BoxConstraints(minHeight: 24),
      decoration: BoxDecoration(
        color: rowColor,
        border: Border(left: BorderSide(color: stripeColor, width: 3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: gutterWidth,
            padding: const EdgeInsets.only(top: 4, right: 7, bottom: 4),
            color: gutterColor,
            alignment: Alignment.topRight,
            child: Text(
              number == null ? '' : '$number',
              style: TextStyle(
                color: foreground,
                fontFamily: 'Menlo',
                fontSize: _reviewDiffFontSize,
                height: _reviewDiffLineHeight,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(8, 4, 10, 4),
              child: RichText(
                softWrap: false,
                overflow: TextOverflow.visible,
                text: TextSpan(
                  style: const TextStyle(
                    color: Color(0xfff2f4f8),
                    fontFamily: 'Menlo',
                    fontSize: _reviewDiffFontSize,
                    height: _reviewDiffLineHeight,
                    fontWeight: FontWeight.w400,
                  ),
                  children: _diffCodeSpans(line.text),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffFileCard extends StatelessWidget {
  const _DiffFileCard({
    required this.file,
    this.selected = false,
  });

  final DiffFileSummary file;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 8),
      decoration: BoxDecoration(
        color: selected ? const Color(0x0f3b82f6) : Colors.transparent,
        borderRadius: BorderRadius.circular(8),
        border: selected
            ? Border.all(color: const Color(0x663b82f6))
            : Border.all(color: Colors.transparent),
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
              style: TextStyle(
                color: selected ? _blue : _text,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: const TextStyle(color: _green, fontWeight: FontWeight.w400),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w400),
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

enum ReviewDiffLineKind { context, added, removed, meta, collapsed }

class ReviewDiffLine {
  const ReviewDiffLine({
    required this.kind,
    required this.text,
    this.oldNumber,
    this.newNumber,
  });

  final ReviewDiffLineKind kind;
  final String text;
  final int? oldNumber;
  final int? newNumber;
}

class ReviewDiffFile {
  const ReviewDiffFile({
    required this.path,
    required this.added,
    required this.removed,
    required this.lines,
  });

  final String path;
  final int added;
  final int removed;
  final List<ReviewDiffLine> lines;
}

List<ReviewDiffFile> orderReviewDiffFilesBySelection(
  List<ReviewDiffFile> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<DiffFileSummary> orderDiffSummariesBySelection(
  List<DiffFileSummary> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<ReviewDiffFile> parseReviewDiffFiles(String rawDiff) {
  final files = <ReviewDiffFile>[];
  String? currentPath;
  var added = 0;
  var removed = 0;
  var rows = <ReviewDiffLine>[];
  int? oldLine;
  int? newLine;
  int? lastNewLine;

  void flush() {
    final path = currentPath?.trim();
    if (path == null || path.isEmpty) {
      return;
    }
    files.add(ReviewDiffFile(
      path: path,
      added: added,
      removed: removed,
      lines: List<ReviewDiffLine>.unmodifiable(rows),
    ));
    currentPath = null;
    added = 0;
    removed = 0;
    rows = <ReviewDiffLine>[];
    oldLine = null;
    newLine = null;
    lastNewLine = null;
  }

  void addCollapsed(int count) {
    if (count <= 0) {
      return;
    }
    rows.add(ReviewDiffLine(
      kind: ReviewDiffLineKind.collapsed,
      text: '$count unmodified ${count == 1 ? 'line' : 'lines'}',
    ));
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      currentPath = _reviewDiffPathFromGitLine(line);
      continue;
    }
    if (line.startsWith('+++ ')) {
      final path = _reviewDiffPathFromFileMarker(line.substring(4));
      if (path.isNotEmpty) {
        currentPath = path;
      }
      continue;
    }
    if (line.startsWith('@@ ')) {
      final hunk = RegExp(
        r'^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@',
      ).firstMatch(line);
      if (hunk == null) {
        rows.add(ReviewDiffLine(
          kind: ReviewDiffLineKind.meta,
          text: line,
        ));
        continue;
      }
      oldLine = int.tryParse(hunk.group(1) ?? '');
      newLine = int.tryParse(hunk.group(2) ?? '');
      final nextLine = newLine;
      if (nextLine != null) {
        final hiddenBefore =
            rows.isEmpty ? nextLine - 1 : nextLine - (lastNewLine ?? 0) - 1;
        addCollapsed(hiddenBefore);
      }
      continue;
    }
    if (currentPath == null || oldLine == null || newLine == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      final number = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.added,
        newNumber: number,
        text: line.substring(1),
      ));
      newLine = number + 1;
      lastNewLine = number;
      added++;
      continue;
    }
    if (line.startsWith('-') && !line.startsWith('---')) {
      final number = oldLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.removed,
        oldNumber: number,
        text: line.substring(1),
      ));
      oldLine = number + 1;
      removed++;
      continue;
    }
    if (line.startsWith(' ')) {
      final oldNumber = oldLine!;
      final newNumber = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.context,
        oldNumber: oldNumber,
        newNumber: newNumber,
        text: line.substring(1),
      ));
      oldLine = oldNumber + 1;
      newLine = newNumber + 1;
      lastNewLine = newNumber;
      continue;
    }
    if (line.startsWith('\\')) {
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.meta,
        text: line,
      ));
    }
  }
  flush();
  return files
      .where(
          (file) => file.lines.isNotEmpty || file.added > 0 || file.removed > 0)
      .toList();
}

String _reviewDiffPathFromGitLine(String line) {
  final marker = RegExp(r' b/(.+)$').firstMatch(line);
  if (marker != null) {
    return marker.group(1)?.replaceAll('"', '').trim() ?? '';
  }
  return line.replaceFirst('diff --git ', '').replaceAll('"', '').trim();
}

String _reviewDiffPathFromFileMarker(String marker) {
  final path = marker.trim().replaceAll('"', '');
  if (path == '/dev/null') {
    return '';
  }
  if (path.startsWith('b/')) {
    return path.substring(2);
  }
  if (path.startsWith('a/')) {
    return path.substring(2);
  }
  return path;
}

double _diffCodePreferredWidth(List<ReviewDiffLine> lines) {
  final gutterWidth = _diffLineNumberGutterWidth(lines);
  var width = 620.0;
  for (final line in lines) {
    final candidate = gutterWidth + 24 + (line.text.length * 7.4);
    if (candidate > width) {
      width = candidate;
    }
  }
  if (width > 2200) {
    return 2200;
  }
  return width;
}

double _diffLineNumberGutterWidth(List<ReviewDiffLine> lines) {
  var maxNumber = 0;
  for (final line in lines) {
    maxNumber = math.max(maxNumber, line.oldNumber ?? 0);
    maxNumber = math.max(maxNumber, line.newNumber ?? 0);
  }
  final digits = maxNumber <= 0 ? 1 : maxNumber.toString().length;
  return (20 + (digits * 7)).clamp(34.0, 58.0).toDouble();
}

List<TextSpan> _diffCodeSpans(String code) {
  final text = code.isEmpty ? ' ' : code;
  final pattern = RegExp(
    r'''(`[^`]*`|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|//.*|\b(?:package|import|func|type|struct|interface|return|if|else|for|range|switch|case|default|var|const|final|class|extends|required|async|await|try|catch|new|nil|null|true|false)\b|\b[A-Z][A-Za-z0-9_]*\??\b|\b\d+(?:\.\d+)?\b)''',
  );
  final spans = <TextSpan>[];
  var index = 0;
  for (final match in pattern.allMatches(text)) {
    if (match.start > index) {
      spans.add(TextSpan(text: text.substring(index, match.start)));
    }
    final token = match.group(0) ?? '';
    spans.add(TextSpan(
      text: token,
      style: TextStyle(color: _diffCodeTokenColor(token)),
    ));
    index = match.end;
  }
  if (index < text.length) {
    spans.add(TextSpan(text: text.substring(index)));
  }
  return spans;
}

Color _diffCodeTokenColor(String token) {
  if (token.startsWith('"') || token.startsWith("'") || token.startsWith('`')) {
    return const Color(0xff8ef28e);
  }
  if (token.startsWith('//')) {
    return const Color(0xff7f8792);
  }
  if (RegExp(r'^\d').hasMatch(token)) {
    return _blue;
  }
  if (RegExp(r'^[A-Z]').hasMatch(token)) {
    return const Color(0xffb875ff);
  }
  return const Color(0xffff7b7b);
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
    required this.onResizeHeight,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final VoidCallback onClear;
  final ValueChanged<double> onResizeHeight;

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
    return DecoratedBox(
      decoration: const BoxDecoration(
        color: _surface,
        border: Border(top: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          _TerminalResizeHandle(onDragDelta: onResizeHeight),
          _TerminalTopBar(
            terminals: terminals,
            activeTerminalId: terminal?.id,
            cwd: cwd,
            onSelectTerminal: onSelectTerminal,
            onCreateTerminal: onCreateTerminal,
            onClear: onClear,
          ),
          const Divider(height: 1, color: _line),
          Expanded(
            child: _TerminalSplitView(
              terminals: terminals,
              activeTerminalId: terminal?.id,
              onSelectTerminal: onSelectTerminal,
            ),
          ),
        ],
      ),
    );
  }
}

class _TerminalResizeHandle extends StatelessWidget {
  const _TerminalResizeHandle({required this.onDragDelta});

  final ValueChanged<double> onDragDelta;

  @override
  Widget build(BuildContext context) {
    return MouseRegion(
      cursor: SystemMouseCursors.resizeUpDown,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onVerticalDragUpdate: (details) => onDragDelta(details.delta.dy),
        child: SizedBox(
          height: 8,
          child: Center(
            child: Container(
              width: 46,
              height: 3,
              decoration: BoxDecoration(
                color: const Color(0x55ffffff),
                borderRadius: BorderRadius.circular(999),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _TerminalSplitView extends StatelessWidget {
  const _TerminalSplitView({
    required this.terminals,
    required this.activeTerminalId,
    required this.onSelectTerminal,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;

  @override
  Widget build(BuildContext context) {
    if (terminals.isEmpty) {
      return const Center(
        child: Text('No terminal active.',
            style: TextStyle(color: Color(0xffa8b0c0))),
      );
    }
    if (terminals.length == 1) {
      return _TerminalPane(
        terminal: terminals.first,
        active: true,
        onTap: () => onSelectTerminal(terminals.first.id),
      );
    }
    if (terminals.length == 2) {
      return Row(
        children: [
          Expanded(
            child: _TerminalPane(
              terminal: terminals[0],
              active: terminals[0].id == activeTerminalId,
              onTap: () => onSelectTerminal(terminals[0].id),
            ),
          ),
          const _TerminalSplitDivider(axis: Axis.vertical),
          Expanded(
            child: _TerminalPane(
              terminal: terminals[1],
              active: terminals[1].id == activeTerminalId,
              onTap: () => onSelectTerminal(terminals[1].id),
            ),
          ),
        ],
      );
    }
    final active = terminals.firstWhere(
      (item) => item.id == activeTerminalId,
      orElse: () => terminals.first,
    );
    final secondary =
        terminals.where((item) => item.id != active.id).toList(growable: false);
    return Row(
      children: [
        Expanded(
          flex: 3,
          child: _TerminalPane(
            terminal: active,
            active: true,
            onTap: () => onSelectTerminal(active.id),
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Expanded(
          flex: 2,
          child: Column(
            children: [
              for (var index = 0; index < secondary.length; index++) ...[
                Expanded(
                  child: _TerminalPane(
                    terminal: secondary[index],
                    active: false,
                    compact: true,
                    onTap: () => onSelectTerminal(secondary[index].id),
                  ),
                ),
                if (index != secondary.length - 1)
                  const _TerminalSplitDivider(axis: Axis.horizontal),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

class _TerminalSplitDivider extends StatelessWidget {
  const _TerminalSplitDivider({required this.axis});

  final Axis axis;

  @override
  Widget build(BuildContext context) {
    if (axis == Axis.vertical) {
      return const VerticalDivider(
        width: 1,
        thickness: 1,
        color: _line,
      );
    }
    return const Divider(
      height: 1,
      thickness: 1,
      color: _line,
    );
  }
}

class _TerminalPane extends StatelessWidget {
  const _TerminalPane({
    required this.terminal,
    required this.active,
    required this.onTap,
    this.compact = false,
  });

  final EmbeddedTerminalSession terminal;
  final bool active;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.translucent,
      onTap: onTap,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color:
              _terminalPaneBackground.withValues(alpha: active ? 0.95 : 0.82),
          border: Border.all(
            color: active ? const Color(0x5578e4c4) : _line,
          ),
        ),
        child: ClipRect(
          child: Column(
            children: [
              _TerminalPaneHeader(terminal: terminal, active: active),
              Expanded(
                child: TerminalView(
                  terminal.terminal,
                  controller: terminal.controller,
                  autofocus: active,
                  backgroundOpacity: active ? 0.9 : 0.82,
                  theme: _tasteCodeTerminalTheme,
                  textStyle: TerminalStyle(
                    fontSize: compact ? 12 : 13,
                    height: 1.22,
                    fontFamily: 'Menlo',
                    fontFamilyFallback: const [
                      'Monaco',
                      'SF Mono',
                      'Courier New',
                      'monospace',
                    ],
                  ),
                  padding: EdgeInsets.symmetric(
                    horizontal: compact ? 9 : 12,
                    vertical: compact ? 7 : 10,
                  ),
                  onSecondaryTapDown: (details, offset) async {
                    final selection = terminal.controller.selection;
                    if (selection != null) {
                      final text = terminal.terminal.buffer.getText(selection);
                      terminal.controller.clearSelection();
                      await Clipboard.setData(ClipboardData(text: text));
                      return;
                    }
                    final data = await Clipboard.getData('text/plain');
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
    );
  }
}

class _TerminalPaneHeader extends StatelessWidget {
  const _TerminalPaneHeader({
    required this.terminal,
    required this.active,
  });

  final EmbeddedTerminalSession terminal;
  final bool active;

  @override
  Widget build(BuildContext context) {
    final title = terminal.title.trim().isNotEmpty
        ? terminal.title.trim()
        : terminal.name;
    return Container(
      height: 28,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      color: const Color(0x361f2430),
      child: Row(
        children: [
          Icon(
            terminal.running ? Icons.circle : Icons.circle_outlined,
            size: 9,
            color: active ? _terminalAccent : _muted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: active ? _terminalText : _muted,
                fontSize: 11,
                fontWeight: FontWeight.w400,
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
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final String cwd;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 30,
      child: Row(
        children: [
          const SizedBox(width: 10),
          const Text(
            'Terminal',
            style: TextStyle(
              color: _terminalText,
              fontSize: 11,
              fontWeight: FontWeight.w400,
            ),
          ),
          const SizedBox(width: 10),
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
              constraints: const BoxConstraints(maxWidth: 220),
              child: Text(
                cwd,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
            ),
          const SizedBox(width: 6),
          _TerminalToolbarButton(
            tooltip: 'Split terminal',
            icon: Icons.call_split,
            onPressed: onCreateTerminal,
          ),
          _TerminalToolbarButton(
            tooltip: 'Clear scrollback',
            icon: Icons.delete_sweep_outlined,
            onPressed: onClear,
          ),
          const SizedBox(width: 8),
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
        height: 24,
        margin: const EdgeInsets.only(right: 5),
        padding: const EdgeInsets.symmetric(horizontal: 8),
        decoration: BoxDecoration(
          color: selected ? const Color(0x22ffffff) : const Color(0x0dffffff),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55ffffff) : Colors.transparent,
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              terminal.running ? Icons.circle : Icons.circle_outlined,
              size: 9,
              color: selected ? _terminalAccent : _muted,
            ),
            const SizedBox(width: 6),
            Text(
              terminal.name,
              style: TextStyle(
                color: selected ? _terminalText : _muted,
                fontSize: 11,
                fontWeight: selected ? FontWeight.w400 : FontWeight.w400,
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
    return Tooltip(
      message: tooltip,
      child: InkResponse(
        onTap: onPressed,
        radius: 16,
        borderRadius: BorderRadius.circular(7),
        child: SizedBox(
          width: 26,
          height: 26,
          child: Icon(
            icon,
            size: 15,
            color: _terminalText.withValues(alpha: 0.68),
          ),
        ),
      ),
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
              fontWeight: FontWeight.w400,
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
                        fontWeight: FontWeight.w400,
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
    final overLimit = contextWindow?.overLimit ?? false;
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
    return Tooltip(
      message:
          'Context window: ${formatContextUsage(used: used, max: max, overLimit: overLimit)} used of ${formatContextTokens(max)}',
      child: SizedBox(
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
                fontWeight: FontWeight.w400,
                height: 1,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDProductBuilderLanding extends StatefulWidget {
  const _GSDProductBuilderLanding({
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.onInsertPrompt,
    required this.onRunPrompt,
  });

  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final ValueChanged<String> onInsertPrompt;
  final Future<void> Function(String) onRunPrompt;

  @override
  State<_GSDProductBuilderLanding> createState() =>
      _GSDProductBuilderLandingState();
}

class _GSDProductBuilderLandingState extends State<_GSDProductBuilderLanding> {
  final _ideaController = TextEditingController();
  final _copyUrlController = TextEditingController(text: 'https://');
  final _copyFeatureController = TextEditingController(text: 'homepage flow');
  GsdProductBuilderMode _mode = GsdProductBuilderMode.home;
  GsdProductType _productType = GsdProductType.appWebsite;
  GsdBuildDepth _buildDepth = GsdBuildDepth.mvp;
  GsdCopyFidelity _copyFidelity = GsdCopyFidelity.asSimilarAsPossible;
  bool _advancedOpen = false;

  @override
  void dispose() {
    _ideaController.dispose();
    _copyUrlController.dispose();
    _copyFeatureController.dispose();
    super.dispose();
  }

  String get _newProductCommand => gsdNewProductCommand(
        idea: _ideaController.text,
        productType: _productType,
        depth: _buildDepth,
        workspacePath: widget.workspacePath,
      );

  String get _copyWebsiteCommand => gsdCopyWebsitePrompt(
        url: _copyUrlController.text,
        feature: _copyFeatureController.text,
        fidelity: _copyFidelity,
      );

  void _setMode(GsdProductBuilderMode mode) {
    setState(() {
      _mode = mode;
      _advancedOpen = false;
    });
  }

  void _insert(String command) {
    widget.onInsertPrompt(command);
  }

  void _run(String command) {
    unawaited(widget.onRunPrompt(command));
  }

  @override
  Widget build(BuildContext context) {
    final planningFiles = gsdPlanningFileStatuses(widget.projectRoot);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0x222f3548), Color(0x16151923)],
        ),
        border: Border.all(color: const Color(0x333b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _GSDProductBuilderHeader(projectName: widget.projectName),
          const SizedBox(height: 22),
          const _GSDWorkflowRail(),
          const SizedBox(height: 18),
          _GSDPlanningStatusStrip(
            files: planningFiles,
            onReviewRoadmap: () => _run(gsdProductBuilderPrompt('roadmap')),
            onCheckProgress: () => _run(gsdProductBuilderPrompt('progress')),
          ),
          const SizedBox(height: 22),
          _GSDModeTabs(
            mode: _mode,
            onChanged: _setMode,
          ),
          const SizedBox(height: 18),
          AnimatedSwitcher(
            duration: const Duration(milliseconds: 180),
            child: KeyedSubtree(
              key: ValueKey(_mode),
              child: _buildModeBody(),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildModeBody() {
    switch (_mode) {
      case GsdProductBuilderMode.home:
        return _GSDHomePanel(
          workspacePath: widget.workspacePath,
          onSelect: _setMode,
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.newProduct:
        return _buildNewProductFlow();
      case GsdProductBuilderMode.improveProject:
        return _GSDCommandPanel(
          icon: Icons.travel_explore_outlined,
          title: 'Improve this project',
          description:
              'Map the current repository, infer use cases, and initialize or update the product roadmap.',
          primaryLabel: 'Explore project',
          primaryCommand: gsdProductBuilderPrompt('improve'),
          secondaryCommands: [
            ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
            ('Continue build', gsdProductBuilderPrompt('continue')),
          ],
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.copyWebsite:
        return _buildCopyWebsiteFlow();
      case GsdProductBuilderMode.progress:
        return _GSDProgressPanel(
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.advanced:
        return _GSDAdvancedCommandPanel(
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
    }
  }

  Widget _buildNewProductFlow() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.add_task_outlined,
          title: 'Build a new product from an idea',
          description:
              'TasteCode will create the product plan, requirements, use cases, roadmap, and first build step.',
        ),
        const SizedBox(height: 16),
        const Text(
          'What are you building?',
          style: TextStyle(color: _text, fontSize: 13),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final type in GsdProductType.values)
              _GSDChoiceChip(
                selected: _productType == type,
                icon: gsdProductTypeIcon(type),
                label: gsdProductTypeLabel(type),
                onTap: () => setState(() => _productType = type),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDTextField(
          controller: _ideaController,
          label: 'Describe your idea',
          hint: 'Example: A desktop app for managing local AI coding projects',
          minLines: 3,
          maxLines: 5,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 18),
        const Text(
          'How should TasteCode plan this?',
          style: TextStyle(color: _text, fontSize: 13),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final depth in GsdBuildDepth.values)
              _GSDDepthCard(
                depth: depth,
                selected: _buildDepth == depth,
                onTap: () => setState(() => _buildDepth = depth),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDPlanningChecklist(command: _newProductCommand),
        const SizedBox(height: 18),
        _GSDActionRow(
          primaryLabel: 'Create product plan',
          onPrimary: () => _run(_newProductCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => _insert(_newProductCommand),
        ),
        _GSDAdvancedDetails(
          open: _advancedOpen,
          command: _newProductCommand,
          paths: const [
            '.planning/PROJECT.md',
            '.planning/REQUIREMENTS.md',
            '.planning/USE_CASES.md',
            '.planning/ROADMAP.md',
            '.planning/STATE.md',
          ],
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
        ),
      ],
    );
  }

  Widget _buildCopyWebsiteFlow() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.language_outlined,
          title: 'Copy a website style or flow',
          description:
              'Create a GSD plan from a URL reference, page type, feature, and target fidelity.',
        ),
        const SizedBox(height: 16),
        _GSDTextField(
          controller: _copyUrlController,
          label: 'Website URL',
          hint: 'https://example.com',
          minLines: 1,
          maxLines: 1,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        _GSDTextField(
          controller: _copyFeatureController,
          label: 'Page or feature',
          hint: 'pricing page, onboarding flow, dashboard layout',
          minLines: 1,
          maxLines: 2,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 14),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final fidelity in GsdCopyFidelity.values)
              _GSDChoiceChip(
                selected: _copyFidelity == fidelity,
                icon: Icons.tune_outlined,
                label: gsdCopyFidelityLabel(fidelity),
                onTap: () => setState(() => _copyFidelity = fidelity),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDActionRow(
          primaryLabel: 'Create reference plan',
          onPrimary: () => _run(_copyWebsiteCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => _insert(_copyWebsiteCommand),
        ),
        _GSDAdvancedDetails(
          open: _advancedOpen,
          command: _copyWebsiteCommand,
          paths: const ['.planning/ROADMAP.md', '.planning/REFERENCE.md'],
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
        ),
      ],
    );
  }
}

class _GSDProductBuilderHeader extends StatelessWidget {
  const _GSDProductBuilderHeader({required this.projectName});

  final String projectName;

  @override
  Widget build(BuildContext context) {
    final project =
        projectName.trim().isEmpty ? 'current workspace' : projectName.trim();
    return Row(
      children: [
        Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: const Color(0x1ff0d35a),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: const Color(0x44f0d35a)),
          ),
          child: const Icon(Icons.route_outlined, color: _yellow),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Product Builder',
                style: TextStyle(
                  color: _text,
                  fontSize: 24,
                  fontWeight: FontWeight.w400,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Plan, build, and review $project with GSD.',
                style: const TextStyle(color: _muted, fontSize: 13),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _GSDModeTabs extends StatelessWidget {
  const _GSDModeTabs({
    required this.mode,
    required this.onChanged,
  });

  final GsdProductBuilderMode mode;
  final ValueChanged<GsdProductBuilderMode> onChanged;

  @override
  Widget build(BuildContext context) {
    const tabs = [
      (GsdProductBuilderMode.home, Icons.home_outlined, 'Home'),
      (GsdProductBuilderMode.newProduct, Icons.add_task_outlined, 'New'),
      (GsdProductBuilderMode.improveProject, Icons.travel_explore, 'Improve'),
      (GsdProductBuilderMode.copyWebsite, Icons.language_outlined, 'Copy'),
      (GsdProductBuilderMode.progress, Icons.fact_check_outlined, 'Progress'),
      (GsdProductBuilderMode.advanced, Icons.terminal, 'Advanced'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final tab in tabs) ...[
            _GSDModeTab(
              selected: mode == tab.$1,
              icon: tab.$2,
              label: tab.$3,
              onTap: () => onChanged(tab.$1),
            ),
            const SizedBox(width: 8),
          ],
        ],
      ),
    );
  }
}

class _GSDModeTab extends StatelessWidget {
  const _GSDModeTab({
    required this.selected,
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 160),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        decoration: BoxDecoration(
          color: selected ? const Color(0x1ff0d35a) : Colors.transparent,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55f0d35a) : const Color(0x223b4352),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _yellow : _muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDHomePanel extends StatelessWidget {
  const _GSDHomePanel({
    required this.workspacePath,
    required this.onSelect,
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final String workspacePath;
  final ValueChanged<GsdProductBuilderMode> onSelect;
  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final actions = [
      (
        Icons.add_task_outlined,
        'Build from an idea',
        'Describe a product and generate planning docs, requirements, and roadmap.',
        GsdProductBuilderMode.newProduct,
      ),
      (
        Icons.travel_explore_outlined,
        'Improve this project',
        'Explore this workspace and initialize a product roadmap from the codebase.',
        GsdProductBuilderMode.improveProject,
      ),
      (
        Icons.language_outlined,
        'Copy website style',
        'Use a reference URL for layout, flow, and interaction planning.',
        GsdProductBuilderMode.copyWebsite,
      ),
      (
        Icons.fact_check_outlined,
        'Check progress',
        'Review current GSD state and get the next recommended action.',
        GsdProductBuilderMode.progress,
      ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.auto_awesome_outlined,
          title: 'What should TasteCode build?',
          description:
              'Start from an idea, an existing project, or a website reference.',
        ),
        const SizedBox(height: 16),
        Wrap(
          spacing: 12,
          runSpacing: 12,
          children: [
            for (final action in actions)
              _GSDActionCard(
                icon: action.$1,
                title: action.$2,
                description: action.$3,
                onTap: () => onSelect(action.$4),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDRoadmapPreview(
          steps: defaultGsdRoadmapPreviewSteps(),
          onStartBuild: () => onRunPrompt(gsdProductBuilderPrompt('build')),
          onReviewRoadmap: () =>
              onRunPrompt(gsdProductBuilderPrompt('roadmap')),
        ),
        const SizedBox(height: 18),
        _GSDPlanPromptPanel(
          workspacePath: workspacePath,
          onInsertPrompt: onInsertPrompt,
        ),
      ],
    );
  }
}

class _GSDRoadmapPreview extends StatelessWidget {
  const _GSDRoadmapPreview({
    required this.steps,
    required this.onStartBuild,
    required this.onReviewRoadmap,
  });

  final List<GsdRoadmapStep> steps;
  final VoidCallback onStartBuild;
  final VoidCallback onReviewRoadmap;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Row(
            children: [
              Icon(Icons.route_outlined, size: 18, color: _yellow),
              SizedBox(width: 8),
              Text(
                'Product roadmap preview',
                style: TextStyle(color: _text, fontSize: 13),
              ),
            ],
          ),
          const SizedBox(height: 12),
          for (final step in steps) _GSDRoadmapPreviewRow(step: step),
          const SizedBox(height: 14),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            children: [
              _GSDInlineButton(
                label: 'Review roadmap',
                icon: Icons.fact_check_outlined,
                onTap: onReviewRoadmap,
              ),
              _GSDInlineButton(
                label: 'Start build session',
                icon: Icons.play_arrow_outlined,
                primary: true,
                onTap: onStartBuild,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _GSDRoadmapPreviewRow extends StatelessWidget {
  const _GSDRoadmapPreviewRow({required this.step});

  final GsdRoadmapStep step;

  @override
  Widget build(BuildContext context) {
    final ready = step.status == GsdStepStatus.ready;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 24,
            height: 24,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: ready ? const Color(0x1ff0d35a) : const Color(0x143b4352),
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(
              '${step.number}',
              style: TextStyle(
                color: ready ? _yellow : _muted,
                fontSize: 11,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        step.title,
                        style: const TextStyle(color: _text, fontSize: 12),
                      ),
                    ),
                    Text(
                      gsdStepStatusLabel(step.status),
                      style: TextStyle(
                        color: ready ? _yellow : _muted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 2),
                Text(
                  step.description,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    height: 1.35,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _GSDPlanningStatusStrip extends StatelessWidget {
  const _GSDPlanningStatusStrip({
    required this.files,
    required this.onReviewRoadmap,
    required this.onCheckProgress,
  });

  final List<GsdPlanningFileStatus> files;
  final VoidCallback onReviewRoadmap;
  final VoidCallback onCheckProgress;

  @override
  Widget build(BuildContext context) {
    final found = files.where((file) => file.exists).length;
    final hasRoadmap =
        files.any((file) => file.name == 'ROADMAP.md' && file.exists);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Row(
        children: [
          Icon(
            found > 0
                ? Icons.folder_copy_outlined
                : Icons.create_new_folder_outlined,
            color: found > 0 ? _green : _muted,
            size: 18,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  found > 0
                      ? '$found/${files.length} planning files found'
                      : 'No product roadmap found in this workspace yet.',
                  style: const TextStyle(color: _text, fontSize: 12),
                ),
                const SizedBox(height: 3),
                Text(
                  found > 0
                      ? files
                          .where((file) => file.exists)
                          .map((file) => file.path)
                          .join(' · ')
                      : 'Create a plan or explore the project to initialize .planning.',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          if (hasRoadmap)
            _GSDInlineButton(
              label: 'Review',
              icon: Icons.fact_check_outlined,
              onTap: onReviewRoadmap,
            ),
          const SizedBox(width: 8),
          _GSDInlineButton(
            label: 'Progress',
            icon: Icons.timeline_outlined,
            onTap: onCheckProgress,
          ),
        ],
      ),
    );
  }
}

class _GSDCommandPanel extends StatelessWidget {
  const _GSDCommandPanel({
    required this.icon,
    required this.title,
    required this.description,
    required this.primaryLabel,
    required this.primaryCommand,
    required this.secondaryCommands,
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final IconData icon;
  final String title;
  final String description;
  final String primaryLabel;
  final String primaryCommand;
  final List<(String, String)> secondaryCommands;
  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _GSDSectionHeader(
          icon: icon,
          title: title,
          description: description,
        ),
        const SizedBox(height: 16),
        _GSDActionRow(
          primaryLabel: primaryLabel,
          onPrimary: () => onRunPrompt(primaryCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => onInsertPrompt(primaryCommand),
        ),
        const SizedBox(height: 14),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final command in secondaryCommands)
              _GSDCommandChip(
                label: command.$1,
                command: command.$2,
                onInsertPrompt: onRunPrompt,
              ),
          ],
        ),
      ],
    );
  }
}

class _GSDProgressPanel extends StatelessWidget {
  const _GSDProgressPanel({
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return _GSDCommandPanel(
      icon: Icons.fact_check_outlined,
      title: 'Continue building this product',
      description:
          'Check the current GSD state, review the roadmap, and continue the active build session.',
      primaryLabel: 'Check progress',
      primaryCommand: gsdProductBuilderPrompt('progress'),
      secondaryCommands: [
        ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
        ('Start build', gsdProductBuilderPrompt('build')),
        ('Continue build', gsdProductBuilderPrompt('continue')),
        ('Complete phase', gsdProductBuilderPrompt('complete')),
      ],
      onRunPrompt: onRunPrompt,
      onInsertPrompt: onInsertPrompt,
    );
  }
}

class _GSDAdvancedCommandPanel extends StatelessWidget {
  const _GSDAdvancedCommandPanel({
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final commands = [
      ('Advanced /gsd', gsdProductBuilderPrompt('advanced')),
      ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
      ('Begin phase 1', gsdProductBuilderPrompt('phase')),
      ('Start autonomous build', gsdProductBuilderPrompt('build')),
      ('Continue build', gsdProductBuilderPrompt('continue')),
      ('Complete phase', gsdProductBuilderPrompt('complete')),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.terminal,
          title: 'Advanced commands',
          description:
              'Use raw workflow commands when you want direct control. Click a command to run it, or insert it from the command tooltip chips elsewhere.',
        ),
        const SizedBox(height: 16),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final command in commands)
              _GSDCommandChip(
                label: command.$1,
                command: command.$2,
                onInsertPrompt: onRunPrompt,
              ),
          ],
        ),
        const SizedBox(height: 12),
        _GSDInlineButton(
          label: 'Insert blank /gsd',
          icon: Icons.edit_note_outlined,
          onTap: () => onInsertPrompt(gsdProductBuilderPrompt('advanced')),
        ),
      ],
    );
  }
}

class _GSDSectionHeader extends StatelessWidget {
  const _GSDSectionHeader({
    required this.icon,
    required this.title,
    required this.description,
  });

  final IconData icon;
  final String title;
  final String description;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, color: _yellow, size: 20),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: const TextStyle(
                  color: _text,
                  fontSize: 16,
                  fontWeight: FontWeight.w400,
                ),
              ),
              const SizedBox(height: 5),
              Text(
                description,
                style: const TextStyle(
                  color: _muted,
                  fontSize: 12,
                  height: 1.35,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _GSDChoiceChip extends StatelessWidget {
  const _GSDChoiceChip({
    required this.selected,
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        decoration: BoxDecoration(
          color: selected ? const Color(0x1ff0d35a) : const Color(0x0f0b0e14),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55f0d35a) : const Color(0x263b4352),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _yellow : _muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDTextField extends StatelessWidget {
  const _GSDTextField({
    required this.controller,
    required this.label,
    required this.hint,
    required this.minLines,
    required this.maxLines,
    required this.onChanged,
  });

  final TextEditingController controller;
  final String label;
  final String hint;
  final int minLines;
  final int maxLines;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      minLines: minLines,
      maxLines: maxLines,
      style: const TextStyle(color: _text, fontSize: 13, height: 1.35),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: const TextStyle(color: _muted, fontSize: 12),
        hintText: hint,
        hintStyle: const TextStyle(color: Color(0xff6f7787), fontSize: 12),
        filled: true,
        fillColor: const Color(0x140b0e14),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x263b4352)),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x263b4352)),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x66f0d35a)),
        ),
      ),
      onChanged: onChanged,
    );
  }
}

class _GSDDepthCard extends StatelessWidget {
  const _GSDDepthCard({
    required this.depth,
    required this.selected,
    required this.onTap,
  });

  final GsdBuildDepth depth;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        width: 250,
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: selected ? const Color(0x1af0d35a) : const Color(0x0f0b0e14),
          borderRadius: BorderRadius.circular(14),
          border: Border.all(
            color: selected ? const Color(0x66f0d35a) : const Color(0x263b4352),
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  selected ? Icons.radio_button_checked : Icons.circle_outlined,
                  size: 16,
                  color: selected ? _yellow : _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    gsdBuildDepthLabel(depth),
                    style: const TextStyle(color: _text, fontSize: 13),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              gsdBuildDepthDescription(depth),
              style: const TextStyle(
                color: _muted,
                fontSize: 11,
                height: 1.35,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDPlanningChecklist extends StatelessWidget {
  const _GSDPlanningChecklist({required this.command});

  final String command;

  @override
  Widget build(BuildContext context) {
    const rows = [
      (Icons.psychology_outlined, 'Understanding your idea'),
      (Icons.description_outlined, 'Writing product summary'),
      (Icons.checklist_outlined, 'Creating requirements and use cases'),
      (Icons.route_outlined, 'Designing roadmap'),
      (Icons.playlist_add_check_outlined, 'Preparing first build step'),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Creating your product plan will run these steps',
            style: TextStyle(color: _text, fontSize: 13),
          ),
          const SizedBox(height: 12),
          for (final row in rows)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Row(
                children: [
                  Icon(row.$1, size: 16, color: _green),
                  const SizedBox(width: 9),
                  Expanded(
                    child: Text(
                      row.$2,
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                  ),
                ],
              ),
            ),
          const SizedBox(height: 6),
          Text(
            command,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: Color(0xff6f7787),
              fontSize: 11,
              fontFamily: 'monospace',
            ),
          ),
        ],
      ),
    );
  }
}

class _GSDActionRow extends StatelessWidget {
  const _GSDActionRow({
    required this.primaryLabel,
    required this.onPrimary,
    required this.secondaryLabel,
    required this.onSecondary,
  });

  final String primaryLabel;
  final VoidCallback onPrimary;
  final String secondaryLabel;
  final VoidCallback onSecondary;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 10,
      runSpacing: 10,
      children: [
        _GSDInlineButton(
          label: primaryLabel,
          icon: Icons.arrow_forward,
          primary: true,
          onTap: onPrimary,
        ),
        _GSDInlineButton(
          label: secondaryLabel,
          icon: Icons.edit_note_outlined,
          onTap: onSecondary,
        ),
      ],
    );
  }
}

class _GSDInlineButton extends StatelessWidget {
  const _GSDInlineButton({
    required this.label,
    required this.icon,
    required this.onTap,
    this.primary = false,
  });

  final String label;
  final IconData icon;
  final VoidCallback onTap;
  final bool primary;

  @override
  Widget build(BuildContext context) {
    return TextButton.icon(
      onPressed: onTap,
      icon: Icon(icon, size: 16),
      label: Text(label),
      style: TextButton.styleFrom(
        foregroundColor: primary ? _appBackground : _text,
        backgroundColor: primary ? _yellow : const Color(0x11242b3a),
        side: BorderSide(
          color: primary ? const Color(0x88f0d35a) : const Color(0x263b4352),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 10),
        textStyle: const TextStyle(fontSize: 12, fontWeight: FontWeight.w400),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
      ),
    );
  }
}

class _GSDAdvancedDetails extends StatelessWidget {
  const _GSDAdvancedDetails({
    required this.open,
    required this.command,
    required this.paths,
    required this.onToggle,
  });

  final bool open;
  final String command;
  final List<String> paths;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const SizedBox(height: 10),
        TextButton.icon(
          onPressed: onToggle,
          icon: Icon(
            open ? Icons.expand_less : Icons.expand_more,
            size: 16,
            color: _muted,
          ),
          label: const Text('Advanced details'),
          style: TextButton.styleFrom(
            foregroundColor: _muted,
            textStyle: const TextStyle(fontSize: 12),
            padding: EdgeInsets.zero,
          ),
        ),
        AnimatedCrossFade(
          firstChild: const SizedBox.shrink(),
          secondChild: Container(
            width: double.infinity,
            margin: const EdgeInsets.only(top: 8),
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: const Color(0x0f0b0e14),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: const Color(0x223b4352)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  'Command',
                  style: TextStyle(color: _muted, fontSize: 11),
                ),
                const SizedBox(height: 5),
                SelectableText(
                  command,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 11,
                    fontFamily: 'monospace',
                  ),
                ),
                const SizedBox(height: 12),
                const Text(
                  'Planning files',
                  style: TextStyle(color: _muted, fontSize: 11),
                ),
                const SizedBox(height: 5),
                for (final path in paths)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 3),
                    child: SelectableText(
                      path,
                      style: const TextStyle(
                        color: Color(0xffd8dee9),
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ),
              ],
            ),
          ),
          crossFadeState:
              open ? CrossFadeState.showSecond : CrossFadeState.showFirst,
          duration: const Duration(milliseconds: 160),
        ),
      ],
    );
  }
}

class _GSDWorkflowRail extends StatelessWidget {
  const _GSDWorkflowRail();

  @override
  Widget build(BuildContext context) {
    const steps = [
      ('1', 'Plan', 'Capture idea and constraints'),
      ('2', 'Roadmap', 'Turn docs into phases'),
      ('3', 'Build', 'Run the next phase'),
      ('4', 'Ship', 'Review and complete'),
    ];
    return Wrap(
      spacing: 10,
      runSpacing: 10,
      children: [
        for (final step in steps)
          Container(
            width: 186,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
            decoration: BoxDecoration(
              color: const Color(0x0f0b0e14),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: const Color(0x223b4352)),
            ),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: const Color(0x1ff0d35a),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Text(
                    step.$1,
                    style: const TextStyle(
                      color: _yellow,
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        step.$2,
                        style: const TextStyle(color: _text, fontSize: 12),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        step.$3,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 10),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _GSDPlanPromptPanel extends StatelessWidget {
  const _GSDPlanPromptPanel({
    required this.workspacePath,
    required this.onInsertPrompt,
  });

  final String workspacePath;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final presets = gsdProductBuilderPresetBriefs();
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Row(
            children: [
              Icon(Icons.edit_note_outlined, size: 18, color: _yellow),
              SizedBox(width: 8),
              Text(
                'Start with a stronger product brief',
                style: TextStyle(color: _text, fontSize: 13),
              ),
            ],
          ),
          const SizedBox(height: 6),
          const Text(
            'Pick a preset, then edit the inserted command in the composer with your product idea, users, must-have features, and constraints.',
            style: TextStyle(color: _muted, fontSize: 12, height: 1.35),
          ),
          const SizedBox(height: 14),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            children: [
              for (final brief in presets)
                _GSDPresetBriefChip(
                  brief: brief,
                  workspacePath: workspacePath,
                  onTap: () => onInsertPrompt(gsdNewProductCommand(
                    idea: brief,
                    productType: GsdProductType.notSure,
                    depth: GsdBuildDepth.mvp,
                    workspacePath: workspacePath,
                  )),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _GSDPresetBriefChip extends StatelessWidget {
  const _GSDPresetBriefChip({
    required this.brief,
    required this.workspacePath,
    required this.onTap,
  });

  final String brief;
  final String workspacePath;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return ActionChip(
      avatar: const Icon(Icons.auto_awesome_outlined, size: 15, color: _yellow),
      label: SizedBox(
        width: 240,
        child: Text(
          brief,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
        ),
      ),
      tooltip: gsdNewProductCommand(
        idea: brief,
        productType: GsdProductType.notSure,
        depth: GsdBuildDepth.mvp,
        workspacePath: workspacePath,
      ),
      backgroundColor: const Color(0x11242b3a),
      side: const BorderSide(color: Color(0x263b4352)),
      labelStyle: const TextStyle(color: _text, fontSize: 11, height: 1.25),
      onPressed: onTap,
    );
  }
}

class _GSDActionCard extends StatelessWidget {
  const _GSDActionCard({
    required this.icon,
    required this.title,
    required this.description,
    required this.onTap,
  });

  final IconData icon;
  final String title;
  final String description;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Container(
        width: 392,
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: const Color(0x11242b3a),
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: const Color(0x263b4352)),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, size: 20, color: _yellow),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: const TextStyle(color: _text, fontSize: 13),
                  ),
                  const SizedBox(height: 5),
                  Text(
                    description,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 12,
                      height: 1.35,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            const Icon(Icons.arrow_forward, size: 16, color: _muted),
          ],
        ),
      ),
    );
  }
}

class _GSDCommandChip extends StatelessWidget {
  const _GSDCommandChip({
    required this.label,
    required this.command,
    required this.onInsertPrompt,
  });

  final String label;
  final String command;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return ActionChip(
      avatar: const Icon(Icons.terminal, size: 15, color: _yellow),
      label: Text(label),
      tooltip: command,
      backgroundColor: const Color(0x11242b3a),
      side: const BorderSide(color: Color(0x263b4352)),
      labelStyle: const TextStyle(color: _text, fontSize: 12),
      onPressed: () => onInsertPrompt(command),
    );
  }
}

class _NewChatWelcomeBanner extends StatefulWidget {
  const _NewChatWelcomeBanner({required this.projectName});

  final String projectName;

  @override
  State<_NewChatWelcomeBanner> createState() => _NewChatWelcomeBannerState();
}

class _NewChatWelcomeBannerState extends State<_NewChatWelcomeBanner>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final int _questionIndex;

  @override
  void initState() {
    super.initState();
    _questionIndex = math.Random().nextInt(3);
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2200),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final question = newChatWelcomeQuestion(
      projectName: widget.projectName,
      index: _questionIndex,
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        final availableWidth = constraints.maxWidth.isFinite
            ? constraints.maxWidth
            : MediaQuery.sizeOf(context).width;
        final textWidth = math.min(620.0, availableWidth);
        final fontSize = newChatWelcomeFontSize(
          width: textWidth,
          text: question,
        );
        return AnimatedBuilder(
          animation: _controller,
          builder: (context, _) {
            final t = _controller.value;
            final gradientBegin = Alignment(-1.0 + t * 0.7, -0.25);
            final gradientEnd = Alignment(0.45 + t * 0.7, 0.28);
            return Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'New chat',
                  style: TextStyle(
                    color: _muted,
                    fontSize: 12,
                    fontWeight: FontWeight.w400,
                  ),
                ),
                const SizedBox(height: 8),
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 620),
                  child: ShaderMask(
                    blendMode: BlendMode.srcIn,
                    shaderCallback: (bounds) {
                      return LinearGradient(
                        begin: gradientBegin,
                        end: gradientEnd,
                        colors: const [
                          Color(0xffd8dee9),
                          Colors.white,
                          Color(0xfff7f9fc),
                          Color(0xffcfd7e6),
                        ],
                        stops: const [0, 0.36, 0.68, 1],
                      ).createShader(bounds);
                    },
                    child: Text(
                      question,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        color: Colors.white,
                        fontSize: fontSize,
                        fontWeight: FontWeight.w600,
                        letterSpacing: 0,
                        height: 1.12,
                      ),
                    ),
                  ),
                ),
              ],
            );
          },
        );
      },
    );
  }
}

String newChatWelcomeQuestion({
  required String projectName,
  required int index,
}) {
  final project =
      projectName.trim().isEmpty ? 'this project' : projectName.trim();
  final questions = [
    'How can I help you today?',
    'How are you today?',
    'What should I build with $project?',
  ];
  return questions[index.abs() % questions.length];
}

double newChatWelcomeFontSize({
  required double width,
  required String text,
}) {
  var size = 26.0;
  if (width < 560) {
    size = 24.0;
  }
  if (width < 420 || text.length > 48) {
    size = 22.0;
  }
  if (width < 340 || text.length > 64) {
    size = 20.0;
  }
  return size;
}

class _NewChatGuide extends StatelessWidget {
  const _NewChatGuide({required this.onInsertPrompt});

  final ValueChanged<String> onInsertPrompt;

  static const _actions = [
    _NewChatGuideAction(
      icon: Icons.travel_explore,
      title: 'Explore codebase',
      description: 'Map structure and entry points',
      prompt: '/gsd explore',
    ),
    _NewChatGuideAction(
      icon: Icons.route_outlined,
      title: 'Plan next work',
      description: 'Load the current roadmap step',
      prompt: '/gsd next',
    ),
    _NewChatGuideAction(
      icon: Icons.fact_check_outlined,
      title: 'Review changes',
      description: 'Check risks and changed files',
      prompt: 'Review current changes and list risks before commit.',
    ),
    _NewChatGuideAction(
      icon: Icons.bug_report_outlined,
      title: 'Debug issue',
      description: 'Investigate a bug from symptoms',
      prompt: '/gsd debug ',
    ),
  ];

  @override
  Widget build(BuildContext context) {
    return Wrap(
      alignment: WrapAlignment.center,
      spacing: 10,
      runSpacing: 10,
      children: [
        for (final action in _actions)
          _NewChatGuideChip(
            action: action,
            onTap: () => onInsertPrompt(action.prompt),
          ),
      ],
    );
  }
}

class _NewChatGuideChip extends StatelessWidget {
  const _NewChatGuideChip({
    required this.action,
    required this.onTap,
  });

  final _NewChatGuideAction action;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Container(
        width: 198,
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 10),
        decoration: BoxDecoration(
          color: const Color(0x10ffffff),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: const Color(0x223b4352)),
        ),
        child: Row(
          children: [
            Icon(action.icon, color: _yellow, size: 18),
            const SizedBox(width: 9),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    action.title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 12,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    action.description,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _NewChatGuideAction {
  const _NewChatGuideAction({
    required this.icon,
    required this.title,
    required this.description,
    required this.prompt,
  });

  final IconData icon;
  final String title;
  final String description;
  final String prompt;
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.gitStatus,
    required this.permissionMode,
    required this.contextWindow,
    required this.status,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.todos,
    required this.attachments,
    required this.queuedInputs,
    required this.dropActive,
    this.padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    required this.onInsertQuickPrompt,
    required this.onPickAttachments,
    required this.onFilesDropped,
    required this.onRemoveAttachment,
    required this.onRemoveQueuedInput,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final String status;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final List<TodoListItem> todos;
  final List<ChatAttachment> attachments;
  final List<QueuedChatInput> queuedInputs;
  final bool dropActive;
  final EdgeInsetsGeometry padding;
  final ValueChanged<String> onInsertQuickPrompt;
  final VoidCallback onPickAttachments;
  final ValueChanged<List<XFile>> onFilesDropped;
  final ValueChanged<ChatAttachment> onRemoveAttachment;
  final ValueChanged<QueuedChatInput> onRemoveQueuedInput;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;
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
        padding: padding,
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
                        _ComposerFooter(
                          busy: busy,
                          attachments: attachments,
                          permissionMode: permissionMode,
                          contextWindow: contextWindow,
                          onPickAttachments: onPickAttachments,
                          onSelectPermissionMode: onSelectPermissionMode,
                          onStopTurn: onStopTurn,
                          onSubmit: onSubmit,
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 5),
                _ComposerMetaLine(
                  session: session,
                  gitStatus: gitStatus,
                  providerChoices: providerChoices,
                  modelChoices: modelChoices,
                  providerLoading: providerLoading,
                  modelLoading: modelLoading,
                  providerError: providerError,
                  modelError: modelError,
                  status: status,
                  onSelectProvider: onSelectProvider,
                  onSelectModel: onSelectModel,
                  onCheckoutBranch: onCheckoutBranch,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _ComposerFooter extends StatelessWidget {
  const _ComposerFooter({
    required this.busy,
    required this.attachments,
    required this.permissionMode,
    required this.contextWindow,
    required this.onPickAttachments,
    required this.onSelectPermissionMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final VoidCallback onPickAttachments;
  final ValueChanged<String> onSelectPermissionMode;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final leftGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.start,
      children: [
        _attachButton(),
        _PermissionModeMenu(
          value: permissionMode,
          onSelected: onSelectPermissionMode,
        ),
      ],
    );
    final rightGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.end,
      children: [
        if (attachments.isNotEmpty) _attachmentCount(),
        if ((contextWindow?.max ?? 0) > 0)
          _ComposerContextProgress(contextWindow: contextWindow),
        if (busy) _stopButton(),
        _sendButton(),
      ],
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 620) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Align(alignment: Alignment.centerLeft, child: leftGroup),
              const SizedBox(height: 8),
              Align(alignment: Alignment.centerRight, child: rightGroup),
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: leftGroup,
              ),
            ),
            const SizedBox(width: 24),
            Flexible(
              fit: FlexFit.loose,
              child: Align(
                alignment: Alignment.centerRight,
                child: rightGroup,
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _attachButton() {
    return Tooltip(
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
    );
  }

  Widget _attachmentCount() {
    return Text(
      '${attachments.length} files',
      style: const TextStyle(
        color: _muted,
        fontSize: 12,
        fontWeight: FontWeight.w400,
      ),
    );
  }

  Widget _stopButton() {
    return Tooltip(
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
    );
  }

  Widget _sendButton() {
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: busy ? const Color(0xff7dd3fc) : _yellow,
            shape: BoxShape.circle,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 18,
            color: const Color(0xff171c28),
          ),
        ),
      ),
    );
  }
}

class _ComposerMetaLine extends StatelessWidget {
  const _ComposerMetaLine({
    required this.session,
    required this.gitStatus,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.status,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
  });

  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final String status;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.only(left: 2),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              _ComposerGitBranch(
                status: gitStatus,
                onSelected: onCheckoutBranch,
              ),
              const SizedBox(width: 6),
              _ComposerProviderMenu(
                session: session,
                choices: providerChoices,
                loading: providerLoading,
                error: providerError,
                fallback: status,
                onSelected: onSelectProvider,
              ),
              const SizedBox(width: 6),
              _ComposerModelMenu(
                session: session,
                choices: providerChoices,
                modelChoices: modelChoices,
                loading: providerLoading || modelLoading,
                error: modelError,
                onSelected: onSelectModel,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ComposerFooterGroup extends StatelessWidget {
  const _ComposerFooterGroup({
    required this.children,
    required this.alignment,
  });

  final List<Widget> children;
  final WrapAlignment alignment;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      alignment: alignment,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: 12,
      runSpacing: 8,
      children: children,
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
                        fontWeight: FontWeight.w400,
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
              fontWeight: FontWeight.w400,
              fontSize: 12,
            ),
          ),
          Icon(Icons.expand_more, color: color, size: 16),
        ],
      ),
    );
  }
}

class _ComposerGitBranch extends StatelessWidget {
  const _ComposerGitBranch({
    required this.status,
    required this.onSelected,
  });

  final RuntimeGitStatus? status;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerGitBranchLabel(status);
    final available = label != 'no git';
    final branches = composerBranchChoices(status);
    final child = _ComposerMetaPill(
      label: 'Branch',
      value: label,
      icon: Icons.call_split,
      color: available ? _yellow : _toolRunningText,
      valueColor: available ? _text : _toolRunningText,
      chevron: branches.isNotEmpty,
    );
    if (branches.isEmpty) {
      return Tooltip(
        message: available ? 'GitHub branch' : 'Git workspace unavailable',
        child: child,
      );
    }
    return Tooltip(
      message: 'Switch Git branch',
      child: PopupMenuButton<String>(
        tooltip: 'Switch Git branch',
        color: _surface,
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final branch in branches)
            PopupMenuItem<String>(
              value: branch.name,
              enabled: !branch.current,
              child: Row(
                children: [
                  Icon(
                    branch.current ? Icons.radio_button_checked : Icons.circle,
                    size: branch.current ? 17 : 8,
                    color: branch.current
                        ? _yellow
                        : (branch.remote ? _muted : _text),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          branch.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: branch.current
                                ? _yellow
                                : (branch.remote ? _muted : _text),
                            fontSize: 13,
                            fontWeight: FontWeight.w400,
                          ),
                        ),
                        if (branch.subject.trim().isNotEmpty ||
                            branch.upstream.trim().isNotEmpty)
                          Text(
                            [
                              if (branch.remote) 'remote',
                              if (branch.upstream.trim().isNotEmpty)
                                branch.upstream.trim(),
                              if (branch.subject.trim().isNotEmpty)
                                branch.subject.trim(),
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _muted,
                              fontSize: 11,
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
        ],
        child: child,
      ),
    );
  }
}

class _ComposerMetaPill extends StatelessWidget {
  const _ComposerMetaPill({
    required this.label,
    required this.value,
    required this.icon,
    required this.color,
    this.valueColor = _text,
    this.loading = false,
    this.error = false,
    this.chevron = false,
  });

  final String label;
  final String value;
  final IconData icon;
  final Color color;
  final Color valueColor;
  final bool loading;
  final bool error;
  final bool chevron;

  @override
  Widget build(BuildContext context) {
    final borderColor = error
        ? const Color(0x44ff6b8a)
        : color == _toolRunningText
            ? const Color(0x183b4352)
            : color.withValues(alpha: 0.18);
    final backgroundColor = error
        ? const Color(0x0cff6b8a)
        : color == _toolRunningText
            ? Colors.transparent
            : color.withValues(alpha: 0.035);
    return Container(
      height: 24,
      constraints: const BoxConstraints(maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(7),
        border: Border.all(color: borderColor),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            loading ? Icons.sync : icon,
            size: 12,
            color: error
                ? _red
                : loading
                    ? _yellow
                    : color,
          ),
          const SizedBox(width: 5),
          Text(
            label,
            style: const TextStyle(
              color: _muted,
              fontSize: 9,
              fontWeight: FontWeight.w400,
            ),
          ),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: error ? _red : valueColor,
                fontSize: 11,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          if (chevron) ...[
            const SizedBox(width: 2),
            Icon(
              Icons.expand_more,
              color: error ? _red : _muted,
              size: 13,
            ),
          ],
        ],
      ),
    );
  }
}

class _ComposerProviderMenu extends StatelessWidget {
  const _ComposerProviderMenu({
    required this.session,
    required this.choices,
    required this.loading,
    required this.error,
    required this.fallback,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final bool loading;
  final String error;
  final String fallback;
  final ValueChanged<RuntimeProviderChoice> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerProviderLabel(session, fallback);
    final menuChoices = choices
        .where((choice) => choice.id.trim().isNotEmpty)
        .toList(growable: false);
    final tooltip = error.trim().isEmpty
        ? 'Switch LLM provider'
        : 'Provider list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Provider',
      value: label,
      icon: Icons.hub_outlined,
      color: _blue,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: menuChoices.isNotEmpty,
    );
    if (menuChoices.isEmpty) {
      return Tooltip(message: tooltip, child: child);
    }
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      enabled: !loading,
      onSelected: (id) {
        final choice = menuChoices.firstWhere(
          (choice) => choice.id == id,
          orElse: () => menuChoices.first,
        );
        onSelected(choice);
      },
      itemBuilder: (context) => [
        for (final choice in menuChoices)
          PopupMenuItem<String>(
            value: choice.id,
            enabled: choice.available,
            child: Row(
              children: [
                Icon(
                  choice.active ? Icons.radio_button_checked : Icons.circle,
                  size: choice.active ? 17 : 8,
                  color: choice.active
                      ? _yellow
                      : (choice.available ? _muted : _toolRunningText),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        choice.displayName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available ? _text : _toolRunningText,
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      Text(
                        choice.summary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available ? _muted : _toolRunningText,
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
      child: child,
    );
  }
}

class _ComposerModelMenu extends StatelessWidget {
  const _ComposerModelMenu({
    required this.session,
    required this.choices,
    required this.modelChoices,
    required this.loading,
    required this.error,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final List<String> modelChoices;
  final bool loading;
  final String error;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerModelLabel(session);
    final models = composerModelChoices(session, choices, modelChoices);
    final tooltip =
        error.trim().isEmpty ? 'Switch model' : 'Model list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Model',
      value: label,
      icon: Icons.memory_outlined,
      color: _green,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: true,
    );
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      enabled: !loading,
      onSelected: (value) async {
        if (value == '__custom_model__') {
          final custom = await _askForModel(context, label);
          if (custom == null || custom.trim().isEmpty) {
            return;
          }
          onSelected(custom.trim());
          return;
        }
        onSelected(value);
      },
      itemBuilder: (context) => [
        for (final model in models)
          PopupMenuItem<String>(
            value: model,
            child: Row(
              children: [
                Icon(
                  model.trim() == (session?.model.trim() ?? '')
                      ? Icons.radio_button_checked
                      : Icons.circle,
                  size: model.trim() == (session?.model.trim() ?? '') ? 17 : 8,
                  color: model.trim() == (session?.model.trim() ?? '')
                      ? _yellow
                      : _muted,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    model,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (models.isNotEmpty) const PopupMenuDivider(),
        const PopupMenuItem<String>(
          value: '__custom_model__',
          child: Row(
            children: [
              Icon(Icons.edit_outlined, color: _muted, size: 17),
              SizedBox(width: 10),
              Text(
                'Custom model...',
                style: TextStyle(
                  color: _text,
                  fontSize: 13,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ],
          ),
        ),
      ],
      child: child,
    );
  }

  Future<String?> _askForModel(BuildContext context, String current) async {
    final controller = TextEditingController(
      text: current == 'model' ? '' : current,
    );
    try {
      return await showDialog<String>(
        context: context,
        builder: (context) {
          return AlertDialog(
            backgroundColor: _surface,
            title: const Text(
              'Model',
              style: TextStyle(color: _text),
            ),
            content: TextField(
              controller: controller,
              autofocus: true,
              decoration: const InputDecoration(
                hintText: 'model name',
                hintStyle: TextStyle(color: _muted),
              ),
              style: const TextStyle(color: _text),
              onSubmitted: (value) => Navigator.of(context).pop(value),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
                onPressed: () =>
                    Navigator.of(context).pop(controller.text.trim()),
                child: const Text('Use'),
              ),
            ],
          );
        },
      );
    } finally {
      controller.dispose();
    }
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
                    fontWeight: FontWeight.w400,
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
                fontWeight: FontWeight.w400,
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
                      fontWeight: FontWeight.w400,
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
                                fontWeight: FontWeight.w400,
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
                              fontWeight: FontWeight.w400,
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
                                fontWeight: FontWeight.w400,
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
                      fontWeight: FontWeight.w400,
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
                                  active ? FontWeight.w400 : FontWeight.w400,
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
    this.rawDiff = '',
  });

  final List<DiffFileSummary> changedFiles;
  final String rawDiff;

  bool get hasChanges => changedFiles.isNotEmpty;

  int get added => changedFiles.fold<int>(0, (sum, file) => sum + file.added);

  int get removed =>
      changedFiles.fold<int>(0, (sum, file) => sum + file.removed);
}

TurnToolSummary buildTurnToolSummary(List<RuntimeTool> tools) {
  final files = <String, DiffFileSummary>{};
  final rawDiffs = <String>[];
  for (final tool in tools) {
    final rawDiff = extractToolRawDiff(tool);
    if (rawDiff.isNotEmpty) {
      rawDiffs.add(rawDiff);
    }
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
  return TurnToolSummary(
    changedFiles: files.values.take(12).toList(),
    rawDiff: rawDiffs.join('\n'),
  );
}

TurnToolSummary? latestTurnChangeSummary(Iterable<ChatMessage> messages) {
  for (final message in messages.toList().reversed) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    return buildTurnToolSummary(message.tools.values.toList());
  }
  return null;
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

String extractToolRawDiff(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && parseDiffFileSummaries(gitDiff).isNotEmpty) {
    return gitDiff;
  }
  if (parseDiffFileSummaries(tool.output).isNotEmpty) {
    return tool.output;
  }
  return '';
}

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
  final completedLegacyTimeout =
      _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap);
  final color = tool.isError && !completedLegacyTimeout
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

String toolLineStatusText(RuntimeTool tool) {
  final meta = toolStatusMeta(tool).trim();
  if (meta.isNotEmpty) {
    return meta;
  }
  if (tool.running) {
    return 'running';
  }
  if (tool.isError) {
    return 'error';
  }
  return '';
}

bool toolLineSucceeded(RuntimeTool tool) {
  if (tool.running || toolLineFailed(tool)) {
    return false;
  }
  final label = _toolStatusLabel(tool, _decodeToolMap(tool.output)).trim();
  return label.isEmpty || label == 'success';
}

bool toolLineFailed(RuntimeTool tool) {
  if (tool.running) {
    return false;
  }
  final status = _toolStatusLabel(tool, _decodeToolMap(tool.output));
  if (status == 'success') {
    return false;
  }
  if (tool.isError) {
    return true;
  }
  return _toolStatusIsFailure(status);
}

bool _toolStatusIsFailure(String status) {
  final normalized = status.trim().toLowerCase();
  if (normalized.isEmpty || normalized == 'success') {
    return false;
  }
  if (normalized == 'timeout' ||
      normalized == 'idle_timeout' ||
      normalized == 'idle timeout' ||
      normalized == 'interrupted' ||
      normalized == 'error' ||
      normalized == 'failed' ||
      normalized == 'failure') {
    return true;
  }
  return normalized.startsWith('exit ') ||
      normalized.startsWith('exit_code:') ||
      normalized.startsWith('exit code');
}

String _successStatusMeta(String statusText) {
  var text = statusText.trim();
  if (text == 'success') {
    return '';
  }
  if (text.startsWith('success · ')) {
    return text.substring('success · '.length).trim();
  }
  return text;
}

String toolLineSecondaryMeta(RuntimeTool tool, ToolLineSummary summary) {
  final meta = summary.meta.trim();
  if (meta.isEmpty) {
    return '';
  }
  final status = toolLineStatusText(tool);
  if (status.isEmpty) {
    return meta;
  }
  if (meta == status) {
    return '';
  }
  final prefix = '$status · ';
  if (meta.startsWith(prefix)) {
    return meta.substring(prefix.length).trim();
  }
  return meta;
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
  final completedLegacyTimeout =
      _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap);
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
    final stderrLines = _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap)
        ? const <String>[]
        : _nonLegacyTimeoutStderrLines(
            _firstKnownToolString(outputMap, const ['stderr']),
          );
    add('folder', cwd);
    final autoInstall = _bashAutoInstallPreview(outputMap);
    add('install', autoInstall,
        isError:
            autoInstall.contains('failed') || autoInstall.contains('skipped'));
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
    add('stdout', _firstKnownToolString(outputMap, const ['stdout']));
    add('stderr', stderrLines.join('\n'), isError: true);
  } else if (isFileChangeTool(tool)) {
    final totals = _toolChangeTotals(tool);
    if (totals.added > 0 || totals.removed > 0) {
      add('changes', '+${totals.added} -${totals.removed}');
    }
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
  } else if (simple == 'todo') {
    final todos = _friendlyTodoDetail(inputMap, outputMap);
    if (todos.isNotEmpty) {
      add('todos', todos);
    }
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
  } else {
    _addFriendlyKnownFields(add, inputMap);
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
    if (details.length < 4) {
      _addFriendlyGenericFields(add, inputMap);
    }
  }

  if (tool.isError &&
      !completedLegacyTimeout &&
      details.every((detail) => !detail.isError)) {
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
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return 'error';
  }
  if (_bashOutputLooksCompletedDespiteLegacyTimeout(outputMap)) {
    return 'success';
  }
  if (_bool(outputMap['interrupted'])) {
    final reason = _string(outputMap['returnCodeInterpretation'],
            fallback: _string(outputMap['return_code_interpretation']))
        .trim();
    return reason.isEmpty ? 'interrupted' : reason;
  }
  final interpretation = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim();
  if (interpretation.startsWith('exit_code:')) {
    final code = interpretation.substring('exit_code:'.length).trim();
    return code == '0' ? 'success' : 'exit $code';
  }
  if (interpretation.isNotEmpty) {
    if (interpretation == 'ok' ||
        interpretation == 'done' ||
        interpretation == 'completed') {
      return 'success';
    }
    return interpretation.replaceAll('_', ' ');
  }
  final exitCode = _optionalInt(outputMap['exitCode']) ??
      _optionalInt(outputMap['exit_code']) ??
      _optionalInt(outputMap['returnCode']) ??
      _optionalInt(outputMap['return_code']);
  if (exitCode != null) {
    return exitCode == 0 ? 'success' : 'exit $exitCode';
  }
  if (simplifyToolName(tool.name) == 'terminal' &&
      _toolFailureEvidenceTextLooksLikeFailure(
        outputMap.isEmpty ? tool.output : _toolFailureEvidenceText(outputMap),
      )) {
    return 'error';
  }
  if (tool.isError) {
    return 'error';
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

bool _bashOutputLooksCompletedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return false;
  }
  final stdout = _string(outputMap['stdout']).trim();
  if (stdout.isEmpty) {
    return false;
  }
  return _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).isEmpty;
}

bool _bashOutputLooksFailedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  return _toolFailureEvidenceTextLooksLikeFailure(
    _toolFailureEvidenceText(outputMap),
  );
}

bool _isLegacyTimeoutReason(String reason) {
  return reason == 'timeout' ||
      reason == 'idle_timeout' ||
      reason == 'idle timeout';
}

List<String> _nonLegacyTimeoutStderrLines(String stderr) {
  final lines = stderr
      .split('\n')
      .map((line) => line.trimRight())
      .where((line) => line.trim().isNotEmpty)
      .toList();
  return [
    for (final line in lines)
      if (!_isLegacyTimeoutMarker(line)) line,
  ];
}

bool _isLegacyTimeoutMarker(String text) {
  final lower = text.trim().toLowerCase();
  return lower == 'command interrupted: timeout' ||
      lower == 'command interrupted: idle_timeout' ||
      lower == 'command interrupted: idle timeout' ||
      lower == 'command exceeded timeout' ||
      lower.startsWith('command exceeded timeout of ');
}

String _toolFailureEvidenceText(Map<String, dynamic> outputMap) {
  return [
    _string(outputMap['stdout']),
    _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).join('\n'),
    _string(outputMap['error']),
    _string(outputMap['message']),
    _string(outputMap['detail']),
  ].where((item) => item.trim().isNotEmpty).join('\n');
}

bool _toolFailureEvidenceTextLooksLikeFailure(String text) {
  final lower = text.toLowerCase();
  if (lower.trim().isEmpty) {
    return false;
  }
  return lower.contains('traceback (most recent call last)') ||
      lower.contains('filenotfounderror') ||
      lower.contains('modulenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('systemexit') ||
      lower.contains('target block not found') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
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

String formatChatConversationTranscript(ChatConversation chat) {
  final messages = chat.messages.where(_chatMessageHasTranscriptContent);
  if (messages.isEmpty) {
    return '';
  }
  final lines = <String>[
    '# ${chat.resolvedTitle}',
    if (chat.workspacePath.trim().isNotEmpty)
      'Workspace: ${chat.workspacePath}',
    'Messages: ${chat.userCount} user / ${chat.assistantCount} assistant',
    '',
  ];
  for (final message in messages) {
    final role = message.role == MessageRole.user ? 'User' : 'Assistant';
    lines.add('## $role');
    final body = formatChatMessageTranscript(message).trimRight();
    if (body.isNotEmpty) {
      lines.add(body);
    }
    lines.add('');
  }
  return '${lines.join('\n').trimRight()}\n';
}

String formatChatMessageCopyText(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return message.text.trimRight();
  }
  final textBlocks = <String>[];
  for (final element in message.displayElements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    final text = element.text.trimRight();
    if (text.isNotEmpty) {
      textBlocks.add(text);
    }
  }
  if (textBlocks.isNotEmpty) {
    return textBlocks.join('\n\n').trimRight();
  }
  return message.text.trimRight();
}

Future<void> copyChatMessageText(
  BuildContext context,
  ChatMessage message,
) async {
  final text = formatChatMessageCopyText(message).trimRight();
  if (text.trim().isEmpty) {
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('Nothing to copy')),
    );
    return;
  }
  await Clipboard.setData(ClipboardData(text: text));
  if (!context.mounted) {
    return;
  }
  final label =
      message.role == MessageRole.user ? 'Prompt copied' : 'Response copied';
  ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(label)));
}

bool _chatMessageHasTranscriptContent(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return message.text.trim().isNotEmpty;
  }
  for (final element in message.displayElements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        if (element.text.trim().isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.tool:
        if (element.tool != null) {
          return true;
        }
        break;
      case ConversationElementKind.ask:
        if (element.ask != null) {
          return true;
        }
        break;
    }
  }
  return false;
}

String formatChatMessageTranscript(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return message.text.trimRight();
  }
  final lines = <String>[];
  for (final element in message.displayElements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        final text = element.text.trimRight();
        if (text.isNotEmpty) {
          lines.add(text);
        }
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          lines.add(_formatTranscriptToolLine(tool));
        }
        break;
      case ConversationElementKind.ask:
        final ask = element.ask;
        if (ask != null) {
          lines.add(_formatTranscriptAsk(ask));
        }
        break;
    }
  }
  return lines.where((line) => line.trim().isNotEmpty).join('\n\n');
}

String _formatTranscriptToolLine(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final parts = <String>[
    summary.title,
    if (summary.meta.trim().isNotEmpty) summary.meta.trim(),
    if (summary.added > 0 || summary.removed > 0)
      '+${summary.added} -${summary.removed}',
    if (summary.filePath.trim().isNotEmpty) summary.filePath.trim(),
  ];
  return '- Tool: ${parts.where((part) => part.trim().isNotEmpty).join(' · ')}';
}

String _formatTranscriptAsk(RuntimeAsk ask) {
  final lines = <String>[
    'Question: ${ask.question.trim()}',
    if (ask.options.isNotEmpty) 'Options: ${ask.options.join(', ')}',
    if (ask.answered && ask.answer.trim().isNotEmpty)
      'Answer: ${ask.answer.trim()}',
  ];
  return lines.where((line) => line.trim().isNotEmpty).join('\n');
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
  final completedLegacyTimeout = _bashOutputLooksCompletedDespiteLegacyTimeout(
      _decodeToolMap(tool.output));
  final lines = <String>[
    summary.title,
    if (tool.running) 'status: running',
    if (tool.isError && !completedLegacyTimeout) 'status: failed',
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
    if (simplifyToolName(tool.name) == 'terminal' &&
        _toolFailureEvidenceTextLooksLikeFailure(raw)) {
      final failurePreview = _rawTerminalFailurePreview(raw);
      if (failurePreview.isNotEmpty) {
        return failurePreview;
      }
    }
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
  if (simple == 'terminal') {
    return _bashToolOutputPreview(parsed);
  }
  if (tool.isError) {
    return _firstToolString(parsed, const [
          'error',
          'message',
          'detail',
          'stderr',
        ]) ??
        _genericToolOutputPreview(parsed);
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
  final autoInstall = _bashAutoInstallPreview(parsed);
  if (autoInstall.isNotEmpty) {
    parts.add(autoInstall);
  }
  final stdout = _string(parsed['stdout']).trimRight();
  final stderr = _string(parsed['stderr']).trimRight();
  final stderrLines = _bashOutputLooksCompletedDespiteLegacyTimeout(parsed)
      ? const <String>[]
      : _nonLegacyTimeoutStderrLines(stderr);
  final failurePreview = _bashFailureOutputPreview(parsed);
  if (failurePreview.isNotEmpty) {
    parts.add(failurePreview);
  }
  if (stdout.isNotEmpty) {
    final stdoutLines = _lineCount(stdout);
    if (failurePreview.isEmpty || stdoutLines > 1) {
      parts.add('stdout $stdoutLines lines');
    }
  }
  if (stderrLines.isNotEmpty) {
    if (failurePreview.isEmpty || stderrLines.length > 1) {
      parts.add('stderr ${stderrLines.length} lines');
    }
  }
  final duration = _toolDurationLabel(parsed);
  if (duration.isNotEmpty) {
    parts.add(duration);
  }
  return parts.join(' · ');
}

String _bashFailureOutputPreview(Map<String, dynamic> parsed) {
  if (!_toolFailureEvidenceTextLooksLikeFailure(
      _toolFailureEvidenceText(parsed))) {
    return '';
  }
  final bestLine = _bestFailureEvidenceLine([
    _string(parsed['stdout']),
    _nonLegacyTimeoutStderrLines(_string(parsed['stderr'])).join('\n'),
    _firstKnownToolString(parsed, const ['error', 'message', 'detail']),
  ]);
  if (bestLine.isNotEmpty) {
    return previewText(bestLine, max: 140);
  }
  final stdout = _string(parsed['stdout']).trimRight();
  final stdoutLine = _firstNonEmptyLine(stdout);
  if (stdoutLine.isNotEmpty) {
    return 'stdout: ${previewText(stdoutLine, max: 140)}';
  }
  final stderrLines = _nonLegacyTimeoutStderrLines(_string(parsed['stderr']));
  final stderrLine = stderrLines.isEmpty ? '' : stderrLines.first;
  if (stderrLine.isNotEmpty) {
    return 'stderr: ${previewText(stderrLine, max: 140)}';
  }
  final error = _firstKnownToolString(parsed, const [
    'error',
    'message',
    'detail',
  ]);
  return error.isEmpty ? '' : previewText(error, max: 140);
}

String _bestFailureEvidenceLine(Iterable<String> texts) {
  final lines = <String>[];
  for (final text in texts) {
    for (final line in text.split('\n')) {
      final trimmed = line.trim();
      if (trimmed.isNotEmpty && !_isLegacyTimeoutMarker(trimmed)) {
        lines.add(trimmed);
      }
    }
  }
  for (final line in lines.reversed) {
    if (_lineLooksLikeSpecificFailure(line)) {
      return line;
    }
  }
  for (final line in lines) {
    if (_toolFailureEvidenceTextLooksLikeFailure(line)) {
      return line;
    }
  }
  return '';
}

bool _lineLooksLikeSpecificFailure(String line) {
  final lower = line.toLowerCase();
  return lower.contains('modulenotfounderror') ||
      lower.contains('importerror') ||
      lower.contains('filenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('nameerror') ||
      lower.contains('typeerror') ||
      lower.contains('valueerror') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}

String _rawTerminalFailurePreview(String raw) {
  final lines = raw
      .split('\n')
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty && !_isLegacyTimeoutMarker(line))
      .toList();
  final bestLine = _bestFailureEvidenceLine(lines);
  if (bestLine.isNotEmpty) {
    return previewText(bestLine, max: 140);
  }
  for (final line in lines) {
    if (_toolFailureEvidenceTextLooksLikeFailure(line)) {
      return previewText(line, max: 140);
    }
  }
  return '';
}

String _firstNonEmptyLine(String text) {
  for (final line in text.split('\n')) {
    final trimmed = line.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String _bashAutoInstallPreview(Map<String, dynamic> parsed) {
  final install = _jsonMap(parsed['autoInstall']);
  if (install.isEmpty) {
    return '';
  }
  final missing = _string(install['missingCommand']);
  final manager = _string(install['manager']);
  final pkg = _string(install['package']);
  final target = missing.isNotEmpty
      ? missing
      : pkg.isNotEmpty
          ? pkg
          : 'tool';
  if (_bool(install['succeeded'])) {
    return manager.isEmpty
        ? 'installed $target'
        : 'installed $target with $manager';
  }
  final reason = _string(install['skippedReason']);
  if (reason.isNotEmpty) {
    return 'install skipped $target: $reason';
  }
  final error = _string(install['error']);
  if (error.isNotEmpty) {
    return 'install failed $target: ${previewText(error, max: 80)}';
  }
  if (_bool(install['attempted'])) {
    return 'install attempted $target';
  }
  return '';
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
        style: const TextStyle(color: _text, fontSize: _toolCallFontSize),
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
                fontSize: _toolCallFontSize,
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
          label: const Text(
            'Copy details',
            style: TextStyle(fontSize: _toolCallFontSize),
          ),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text(
            'Close',
            style: TextStyle(fontSize: _toolCallFontSize),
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
  final raw = name.trim().toLowerCase();
  final compactInput = input.trim().toLowerCase();
  final simple = simplifyToolName(name);
  if (raw.contains('web') ||
      raw.contains('fetch') ||
      raw.contains('browser') ||
      raw.contains('http') ||
      compactInput.contains('"url"') ||
      compactInput.startsWith('http://') ||
      compactInput.startsWith('https://')) {
    return Icons.public;
  }
  if (raw.contains('git') || raw.contains('branch') || raw.contains('commit')) {
    return Icons.account_tree_outlined;
  }
  if (raw.contains('diff') || raw.contains('review')) {
    return Icons.difference_outlined;
  }
  if (raw.contains('video') || raw.contains('movie')) {
    return Icons.movie_outlined;
  }
  if (raw.contains('audio') ||
      raw.contains('voice') ||
      raw.contains('speech')) {
    return Icons.mic_none_outlined;
  }
  if (raw.contains('image') ||
      raw.contains('vision') ||
      raw.contains('photo')) {
    return Icons.image_outlined;
  }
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

enum ArtifactOpenAction { finder, terminal, vscode, copyPath }

class ArtifactFileLink {
  const ArtifactFileLink({
    required this.displayPath,
    required this.reviewPath,
    required this.absolutePath,
  });

  factory ArtifactFileLink.fromPath(String path, String workspacePath) {
    final reviewPath = artifactReviewPath(path, workspacePath);
    final displayPath = reviewPath.trim().isEmpty ? path.trim() : reviewPath;
    return ArtifactFileLink(
      displayPath: displayPath,
      reviewPath: reviewPath,
      absolutePath: artifactAbsolutePath(path, workspacePath),
    );
  }

  final String displayPath;
  final String reviewPath;
  final String absolutePath;
}

Future<void> showArtifactLinkMenu(
  BuildContext context,
  Offset position,
  ArtifactFileLink link,
  Future<void> Function(String path, ArtifactOpenAction action) onOpenArtifact,
) async {
  final selected = await showMenu<ArtifactOpenAction>(
    context: context,
    position: RelativeRect.fromLTRB(
      position.dx,
      position.dy,
      position.dx,
      position.dy,
    ),
    color: _surface,
    items: const [
      PopupMenuItem(
        value: ArtifactOpenAction.finder,
        child: _ArtifactMenuRow(
          icon: Icons.folder_open_outlined,
          label: 'Reveal in Finder',
        ),
      ),
      PopupMenuItem(
        value: ArtifactOpenAction.terminal,
        child: _ArtifactMenuRow(
          icon: Icons.terminal,
          label: 'Open in Terminal',
        ),
      ),
      PopupMenuItem(
        value: ArtifactOpenAction.vscode,
        child: _ArtifactMenuRow(
          icon: Icons.code,
          label: 'Open in VS Code',
        ),
      ),
      PopupMenuDivider(),
      PopupMenuItem(
        value: ArtifactOpenAction.copyPath,
        child: _ArtifactMenuRow(
          icon: Icons.copy,
          label: 'Copy path',
        ),
      ),
    ],
  );
  if (selected == null) {
    return;
  }
  await onOpenArtifact(link.reviewPath, selected);
}

class _ArtifactMenuRow extends StatelessWidget {
  const _ArtifactMenuRow({
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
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
    );
  }
}

double contextProgressPercent({required int used, required int max}) {
  if (max <= 0) {
    return 0;
  }
  return (used / max).clamp(0.0, 1.0).toDouble();
}

int displayContextUsed({required int used, required int max}) {
  if (max > 0 && used > max) {
    return max;
  }
  return used < 0 ? 0 : used;
}

String formatContextUsage({
  required int used,
  required int max,
  bool overLimit = false,
}) {
  final clamped = displayContextUsed(used: used, max: max);
  final suffix = overLimit || (max > 0 && used > max) ? '+' : '';
  return '${formatContextTokens(clamped)}$suffix';
}

RuntimeContext? freshChatRuntimeContext(RuntimeSession? session) {
  if (session == null) {
    return null;
  }
  return RuntimeContext(used: 0, max: session.contextMax);
}

String newLocalChatId(int sequence, {DateTime? now}) {
  final timestamp = (now ?? DateTime.now()).microsecondsSinceEpoch;
  return 'local-$timestamp-$sequence';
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

List<ArtifactFileLink> extractArtifactFileLinks(
  String raw,
  String workspacePath,
) {
  final links = <ArtifactFileLink>[];
  final seen = <String>{};
  for (final candidate in extractArtifactFilePathCandidates(raw)) {
    final link = ArtifactFileLink.fromPath(candidate, workspacePath);
    final key = normalizeArtifactComparePath(link.reviewPath);
    if (key.isEmpty || !seen.add(key)) {
      continue;
    }
    links.add(link);
  }
  return links.take(12).toList(growable: false);
}

List<String> extractArtifactFilePathCandidates(String raw) {
  final text = raw.trim();
  if (text.isEmpty) {
    return const [];
  }
  final candidates = <String>{};
  for (final match in RegExp(
    r'''(?:(?:/[^\s`"'<>()\[\]{}]+)|(?:(?:\.{1,2}/)?(?:[\w.-]+/)+[^\s`"'<>()\[\]{}]+))''',
  ).allMatches(text)) {
    if (match.start >= 1 && text.substring(0, match.start).endsWith(':')) {
      continue;
    }
    final value = cleanArtifactCandidate(match.group(0) ?? '');
    if (looksLikeArtifactFilePath(value)) {
      candidates.add(value);
    }
  }
  return candidates.toList(growable: false);
}

String cleanArtifactCandidate(String raw) {
  var value = raw.trim();
  while (value.isNotEmpty && RegExp(r'''[.,;:!?'"`\])}>]$''').hasMatch(value)) {
    value = value.substring(0, value.length - 1).trimRight();
  }
  return value;
}

bool looksLikeArtifactFilePath(String value) {
  final path = value.trim();
  if (path.isEmpty || _looksLikeExternalLink(path)) {
    return false;
  }
  if (path.contains('://') || path.startsWith('//')) {
    return false;
  }
  final base = _basename(path).toLowerCase();
  if (base.isEmpty || base == '.' || base == '..') {
    return false;
  }
  if (base == 'dockerfile' || base == 'makefile') {
    return true;
  }
  return RegExp(
    r'''\.(go|dart|ts|tsx|js|jsx|mjs|cjs|py|md|json|yaml|yml|toml|rs|css|scss|sass|html|htm|sh|bash|zsh|fish|txt|lock|sql|xml|swift|kt|kts|java|c|cc|cpp|h|hpp|rb|php|vue|svelte|env|gradle|plist|proto|graphql|gql|png|jpg|jpeg|gif|webp|bmp|heic|heif|svg|pdf|csv|mp4|mov|webm|mp3|wav|m4a|srt|vtt)$''',
  ).hasMatch(base);
}

bool _looksLikeExternalLink(String value) {
  final lower = value.trim().toLowerCase();
  return lower.startsWith('http://') ||
      lower.startsWith('https://') ||
      lower.startsWith('mailto:') ||
      lower.startsWith('tel:');
}

String markdownArtifactPath(String href, String workspacePath) {
  final value = href.trim();
  if (value.isEmpty || _looksLikeExternalLink(value)) {
    return '';
  }
  if (value.startsWith('artifact://')) {
    final encoded = value.substring('artifact://'.length);
    return Uri.decodeComponent(encoded);
  }
  final path = cleanArtifactCandidate(value);
  return looksLikeArtifactFilePath(path)
      ? artifactReviewPath(path, workspacePath)
      : '';
}

String artifactAbsolutePath(String path, String workspacePath) {
  var value =
      cleanArtifactCandidate(path).replaceAll('\\', io.Platform.pathSeparator);
  if (value.isEmpty) {
    return '';
  }
  if (value.startsWith('~/')) {
    final home = io.Platform.environment['HOME'] ?? '';
    if (home.isNotEmpty) {
      value = joinWorkspacePath(home, [value.substring(2)]);
    }
  }
  final isWindowsAbsolute = RegExp(r'^[A-Za-z]:[\\/]').hasMatch(value);
  if (value.startsWith('/') || isWindowsAbsolute) {
    return normalizeWorkspacePath(value);
  }
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return normalizeWorkspacePath(value);
  }
  return normalizeWorkspacePath(joinWorkspacePath(workspace, [value]));
}

String artifactReviewPath(String path, String workspacePath) {
  final original = cleanArtifactCandidate(path).replaceAll('\\', '/');
  if (original.isEmpty) {
    return '';
  }
  final workspace = normalizeWorkspacePath(workspacePath).replaceAll('\\', '/');
  final absolute =
      artifactAbsolutePath(original, workspacePath).replaceAll('\\', '/');
  if (workspace.isNotEmpty) {
    final prefix = workspace.endsWith('/') ? workspace : '$workspace/';
    if (absolute == workspace) {
      return _basename(absolute);
    }
    if (absolute.startsWith(prefix)) {
      return absolute.substring(prefix.length);
    }
  }
  if (!original.startsWith('/') && !RegExp(r'^[A-Za-z]:/').hasMatch(original)) {
    return normalizeArtifactComparePath(original);
  }
  return absolute;
}

String normalizeArtifactComparePath(String path) {
  return cleanArtifactCandidate(path)
      .replaceAll('\\', '/')
      .replaceAll(RegExp(r'/+'), '/')
      .replaceFirst(RegExp(r'^\./'), '')
      .trim();
}

bool artifactPathMatchesDiff(String selectedPath, String diffPath) {
  final selected = normalizeArtifactComparePath(selectedPath);
  final diff = normalizeArtifactComparePath(diffPath);
  if (selected.isEmpty || diff.isEmpty) {
    return false;
  }
  if (selected == diff) {
    return true;
  }
  return selected.endsWith('/$diff') || diff.endsWith('/$selected');
}

Future<String> openArtifactPath(
  String absolutePath,
  ArtifactOpenAction action,
) async {
  final target = normalizeWorkspacePath(absolutePath);
  if (target.isEmpty) {
    return '';
  }
  switch (action) {
    case ArtifactOpenAction.finder:
      if (io.Platform.isMacOS) {
        final args = await io.File(target).exists()
            ? ['-R', target]
            : [await artifactParentDirectory(target)];
        await runOpenArtifactProcess('/usr/bin/open', args);
        return 'Opened in Finder';
      }
      final command = io.Platform.isWindows ? 'explorer' : 'xdg-open';
      await runOpenArtifactProcess(
          command, [await artifactParentDirectory(target)]);
      return 'Opened folder';
    case ArtifactOpenAction.terminal:
      final directory = await artifactParentDirectory(target);
      if (io.Platform.isMacOS) {
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Terminal', directory]);
        return 'Opened in Terminal';
      }
      if (io.Platform.isWindows) {
        await runOpenArtifactProcess(
            'cmd', ['/c', 'start', 'cmd', '/K', 'cd', '/d', directory]);
        return 'Opened in Terminal';
      }
      await runOpenArtifactProcess(
          'x-terminal-emulator', ['--working-directory', directory]);
      return 'Opened in Terminal';
    case ArtifactOpenAction.vscode:
      try {
        await runOpenArtifactProcess('code', ['-g', target]);
      } catch (_) {
        if (!io.Platform.isMacOS) {
          rethrow;
        }
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Visual Studio Code', target]);
      }
      return 'Opened in VS Code';
    case ArtifactOpenAction.copyPath:
      return '';
  }
}

Future<String> artifactParentDirectory(String absolutePath) async {
  final directory = io.Directory(absolutePath);
  if (await directory.exists()) {
    return normalizeWorkspacePath(directory.path);
  }
  return normalizeWorkspacePath(io.File(absolutePath).parent.path);
}

Future<void> runOpenArtifactProcess(String command, List<String> args) async {
  final result = await io.Process.run(command, args);
  final stderr = result.stderr?.toString().trim() ?? '';
  final stdout = result.stdout?.toString().trim() ?? '';
  if (result.exitCode != 0) {
    throw Exception(stderr.isNotEmpty
        ? stderr
        : stdout.isNotEmpty
            ? stdout
            : '$command exited ${result.exitCode}');
  }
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
        fontWeight: bold ? FontWeight.w400 : FontWeight.w400,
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
    this.workspacePath = '',
    this.context,
    this.status = 'ready',
  });

  final String id;
  final String title;
  final String workspacePath;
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

  bool get isReusableEmptyChat {
    return messages.isEmpty &&
        toolFeed.isEmpty &&
        queuedInputs.isEmpty &&
        activeAssistant == null &&
        !busy;
  }
}

ChatConversation? findReusableEmptyChat(Iterable<ChatConversation> chats) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat) {
      return chat;
    }
  }
  return null;
}

ChatConversation? findReusableEmptyChatForWorkspace(
  Iterable<ChatConversation> chats,
  String workspacePath,
) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat &&
        sameWorkspacePath(chat.workspacePath, workspacePath)) {
      return chat;
    }
  }
  return null;
}

bool chatVisibleInProjectHistory(ChatConversation chat) {
  return !chat.isReusableEmptyChat;
}

List<ProjectChatHistoryItem> filterArchivedChatHistory(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) {
  if (archivedIds.isEmpty) {
    return history.toList();
  }
  return [
    for (final item in history)
      if (!archivedIds.contains(item.chatId.trim())) item,
  ];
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
    this.temporary = false,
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
  final bool temporary;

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
        '- uploaded ${attachment.kind} "${attachment.name}": ${attachment.path}',
      );
    }
    buffer.writeln();
    buffer.write(
      'Use only these temporary uploaded file paths for this request. '
      'Do not access or infer the original source file paths. '
      'Inspect uploaded image paths when visual context is needed.',
    );
  }
  return buffer.toString().trimRight();
}

Future<ChatAttachment> createTemporaryChatAttachmentFromPath(
  String sourcePath, {
  required String uploadRoot,
}) async {
  final source = io.File(sourcePath.trim());
  if (!await source.exists()) {
    throw io.FileSystemException('file does not exist', source.path);
  }
  final root = io.Directory(uploadRoot.trim());
  await root.create(recursive: true);
  final originalName = _basename(source.path);
  final safeName = sanitizeUploadFileName(originalName);
  final uploadPath = await uniqueUploadFilePath(root.path, safeName);
  final copied = await source.copy(uploadPath);
  return ChatAttachment(
    path: copied.path,
    name: originalName.trim().isEmpty ? safeName : originalName,
    isImage: isImageAttachmentPath(originalName),
    temporary: true,
  );
}

Future<String> uniqueUploadFilePath(String uploadRoot, String fileName) async {
  final safeName = sanitizeUploadFileName(fileName);
  final ext = RegExp(r'\.[^.]*$').firstMatch(safeName)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? safeName
      : safeName.substring(0, safeName.length - ext.length);
  var index = 0;
  while (true) {
    final name = index == 0 ? safeName : '$stem-$index$ext';
    final path = joinWorkspacePath(uploadRoot, [name]);
    if (!await io.File(path).exists()) {
      return path;
    }
    index++;
  }
}

String sanitizeUploadFileName(String name) {
  final base = _basename(name.trim())
      .replaceAll(RegExp(r'[\x00-\x1f\x7f/\\:*?"<>|]+'), '_')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
  if (base.isEmpty || base == '.' || base == '..') {
    return 'upload';
  }
  return base.length > 120 ? base.substring(base.length - 120) : base;
}

Future<void> deleteTemporaryChatAttachments(
  Iterable<ChatAttachment> attachments,
) async {
  for (final attachment in attachments) {
    if (!attachment.temporary) {
      continue;
    }
    try {
      final file = io.File(attachment.path);
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {
      // Temporary upload cleanup should never disrupt chat state.
    }
  }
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

String _firstNonEmpty(Iterable<String> values) {
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String composerGitBranchLabel(RuntimeGitStatus? status) {
  if (status == null) {
    return 'no git';
  }
  final branch = status.currentBranch.trim();
  final head = status.head.trim();
  final dirty = status.dirty ? '*' : '';
  if (branch.isNotEmpty) {
    return '$branch$dirty';
  }
  if (head.isNotEmpty) {
    return '$head$dirty';
  }
  return 'no git';
}

List<RuntimeGitBranch> composerBranchChoices(RuntimeGitStatus? status) {
  if (status == null || status.error.trim().isNotEmpty) {
    return const [];
  }
  final seen = <String>{};
  final branches = <RuntimeGitBranch>[];
  for (final branch in status.branches) {
    final name = branch.name.trim();
    if (name.isEmpty || !seen.add(name)) {
      continue;
    }
    branches.add(branch);
  }
  return branches;
}

String composerProviderLabel(RuntimeSession? session, String fallback) {
  final provider = session?.provider.trim() ?? '';
  return _firstNonEmpty([provider, fallback, 'provider']);
}

String composerModelLabel(RuntimeSession? session) {
  return _firstNonEmpty([session?.model ?? '', 'model']);
}

RuntimeProviderChoice? activeProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  for (final choice in choices) {
    if (choice.active) {
      return choice;
    }
  }
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return null;
  }
  for (final choice in choices) {
    final keys = [
      choice.id,
      choice.label,
      choice.provider,
    ].map((value) => value.trim().toLowerCase());
    if (keys.contains(provider)) {
      return choice;
    }
  }
  return null;
}

List<String> composerModelChoices(
  RuntimeSession? session,
  List<RuntimeProviderChoice> choices,
  List<String> providerModels,
) {
  final active = activeProviderChoice(choices, session);
  final values = <String>[
    session?.model ?? '',
    ...providerModels,
    active?.model ?? '',
    for (final choice in choices)
      if (choice.active) choice.model,
  ];
  final seen = <String>{};
  final models = <String>[];
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      continue;
    }
    final key = trimmed.toLowerCase();
    if (seen.add(key)) {
      models.add(trimmed);
    }
  }
  return models;
}

List<RuntimeProviderChoice> markActiveProviderChoice(
  List<RuntimeProviderChoice> choices,
  String activeId,
) {
  final normalized = activeId.trim().toLowerCase();
  return [
    for (final choice in choices)
      choice.copyWith(
        active: [
          choice.id,
          choice.label,
          choice.provider,
        ].map((value) => value.trim().toLowerCase()).contains(normalized),
      ),
  ];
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
  String? _gitFallbackTerminalId;
  String _gitFallbackTerminalCWD = '';

  Future<RuntimeSession> fetchSession() async {
    final response = await _client.get(_uri('/api/session'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSession.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeProviderChoice>> fetchProviders() async {
    final response = await _client.get(_uri('/api/providers'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['providers'])
        .map((item) => RuntimeProviderChoice.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<String>> fetchProviderModels() async {
    final response = await _client.get(_uri('/api/providers/models'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final error = _string(body['error']);
    if (error.trim().isNotEmpty) {
      throw TasteCodeApiException(response.statusCode, error);
    }
    return _list(body['models'])
        .map((item) => _string(item))
        .where((model) => model.trim().isNotEmpty)
        .toList();
  }

  Future<RuntimeProviderState> switchProvider(
    String id, {
    String? model,
    String? baseUrl,
  }) async {
    final body = <String, String>{'id': id.trim()};
    final trimmedModel = model?.trim() ?? '';
    if (trimmedModel.isNotEmpty) {
      body['model'] = trimmedModel;
    }
    final trimmedBaseUrl = baseUrl?.trim() ?? '';
    if (trimmedBaseUrl.isNotEmpty) {
      body['baseUrl'] = trimmedBaseUrl;
    }
    final response = await _client.post(
      _uri('/api/providers/switch'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeProviderState.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<FileEntry> fetchFiles({int depth = 3, String? cwd}) async {
    final response = await _client
        .get(_uri(_withWorkspaceQuery('/api/files?depth=$depth', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return FileEntry.fromJson(_jsonMap(body['root']));
  }

  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory(
      {String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/chat-history', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['history'])
        .map((item) => ProjectChatHistoryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _client.get(_uri(_withWorkspaceQuery(
        '/api/chat-history/${Uri.encodeComponent(chatId)}', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectChatConversation.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<ChatHistoryMutationResult> archiveProjectChatHistory(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery(
          '/api/chat-history/${Uri.encodeComponent(chatId)}', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived = await archiveLocalProjectChatHistoryFiles(
        workspacePath: cwd!,
        chatId: chatId,
      );
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<ChatHistoryMutationResult> archiveAllProjectChatHistory({
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/chat-history', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived =
          await archiveLocalProjectChatHistoryFiles(workspacePath: cwd!);
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<List<TodoListItem>> fetchTodos({String? chatId, String? cwd}) async {
    final params = <String, String>{};
    if (chatId != null && chatId.trim().isNotEmpty) {
      params['chatId'] = chatId.trim();
    }
    if (cwd != null && cwd.trim().isNotEmpty) {
      params['workspaceRoot'] = cwd.trim();
    }
    final response = await _client.get(_uri(_withQuery('/api/todos', params)));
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

  Future<RuntimeDiff> fetchDiff({String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/diff', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeDiff.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> fetchGitStatus({
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/git/status', cwd)));
    if (response.statusCode == 404 && fallbackCwd != null) {
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> checkoutGitBranch(
    String branch, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/checkout', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'branch': branch}),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      await checkoutGitBranchWithRunner(
        fallbackCwd,
        branch,
        runGit: runGitViaRuntimeTerminal,
      );
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<GitReviewComment>> addGitReviewComment(
    GitReviewCommentDraft draft, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/comments', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(draft.toJson()),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return appendGitReviewCommentViaRuntimeTerminal(fallbackCwd, draft);
    }
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['comments'])
        .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeGitStatus> fetchGitStatusViaRuntimeTerminal(String cwd) {
    return loadGitStatusWithRunner(
      cwd,
      runGit: runGitViaRuntimeTerminal,
      readComments: readGitReviewCommentsViaRuntimeTerminal,
    );
  }

  Future<String> runGitViaRuntimeTerminal(
    String cwd,
    List<String> args,
  ) async {
    return runShellViaRuntimeTerminal(
      cwd,
      'git ${args.map(shellQuote).join(' ')}',
    );
  }

  Future<String> runShellViaRuntimeTerminal(String cwd, String command) async {
    final terminalId = await _gitFallbackTerminal(cwd);
    final event = await runTerminalCommand(terminalId, command);
    if (event.exitCode != 0) {
      final error = event.error.trim().isNotEmpty
          ? event.error.trim()
          : event.output.trim();
      throw Exception(
          error.isEmpty ? 'command failed with exit ${event.exitCode}' : error);
    }
    return event.output;
  }

  Future<String> _gitFallbackTerminal(String cwd) async {
    final normalizedCWD = normalizeWorkspacePath(cwd);
    final existing = _gitFallbackTerminalId;
    if (existing != null &&
        existing.trim().isNotEmpty &&
        sameWorkspacePath(_gitFallbackTerminalCWD, normalizedCWD)) {
      return existing;
    }
    final terminal = await createTerminal(name: 'Git workspace', cwd: cwd);
    _gitFallbackTerminalId = terminal.id;
    _gitFallbackTerminalCWD = normalizedCWD;
    return terminal.id;
  }

  Future<List<GitReviewComment>> readGitReviewCommentsViaRuntimeTerminal(
    String cwd,
  ) async {
    final path = localGitReviewCommentsPath(cwd);
    final raw = await runShellViaRuntimeTerminal(
      cwd,
      'test -f ${shellQuote(path)} && cat ${shellQuote(path)} || true',
    );
    return parseGitReviewCommentsRaw(raw);
  }

  Future<List<GitReviewComment>> appendGitReviewCommentViaRuntimeTerminal(
    String cwd,
    GitReviewCommentDraft draft,
  ) async {
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    final now = DateTime.now().toUtc();
    final comment = GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    );
    final script = [
      'import json, os, sys',
      'path = sys.argv[1]',
      'comment = json.loads(sys.argv[2])',
      'try:',
      '    data = json.load(open(path))',
      'except Exception:',
      '    data = []',
      'if isinstance(data, dict):',
      '    data = data.get("comments", [])',
      'if not isinstance(data, list):',
      '    data = []',
      'data.insert(0, comment)',
      'os.makedirs(os.path.dirname(path), exist_ok=True)',
      'open(path, "w").write(json.dumps(data, indent=2) + "\\n")',
      'print(json.dumps(data))',
    ].join('\n');
    final raw = await runShellViaRuntimeTerminal(
      root,
      [
        'python3',
        '-c',
        shellQuote(script),
        shellQuote(localGitReviewCommentsPath(root)),
        shellQuote(jsonEncode(gitReviewCommentToJson(comment))),
      ].join(' '),
    );
    return parseGitReviewCommentsRaw(raw);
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

  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
  }) async* {
    final body = <String, String>{'input': input};
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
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

  Future<void> stopTurn({
    String? chatId,
    String? workspaceRoot,
  }) async {
    final body = <String, String>{};
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
    }
    final response = await _client.post(
      _uri('/api/turn/stop'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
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

  Future<RuntimeSettings> updateRawSettings(
    String rawJson, {
    String scope = 'project',
  }) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'rawJson': rawJson, 'settingsScope': scope}),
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

  String _withWorkspaceQuery(String path, String? cwd) {
    final workspace = cwd?.trim() ?? '';
    if (workspace.isEmpty) {
      return path;
    }
    return _withQuery(path, {'workspaceRoot': workspace});
  }

  String _withQuery(String path, Map<String, String> params) {
    final filtered = <String, String>{
      for (final entry in params.entries)
        if (entry.value.trim().isNotEmpty) entry.key: entry.value.trim(),
    };
    if (filtered.isEmpty) {
      return path;
    }
    final separator = path.contains('?') ? '&' : '?';
    final query = filtered.entries
        .map((entry) =>
            '${Uri.encodeQueryComponent(entry.key)}=${Uri.encodeQueryComponent(entry.value)}')
        .join('&');
    return '$path$separator$query';
  }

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
  RuntimeSettings({
    required this.webUI,
    required this.permissionMode,
    this.settingsPath = '',
    this.rawJson = '',
    this.projectSettingsPath = '',
    this.projectRawJson = '',
    this.userSettingsPath = '',
    this.userRawJson = '',
  });

  factory RuntimeSettings.fromJson(Map<String, dynamic> json) {
    final settingsPath = _string(json['settingsPath']);
    final rawJson = _string(json['rawJson']);
    return RuntimeSettings(
      webUI: WebUISettings.fromJson(_jsonMap(json['webUI'])),
      permissionMode: normalizePermissionMode(
        _string(
          json['permissionMode'],
          fallback: _permissionModeDangerFullAccess,
        ),
      ),
      settingsPath: settingsPath,
      rawJson: rawJson,
      projectSettingsPath:
          _string(json['projectSettingsPath'], fallback: settingsPath),
      projectRawJson: _string(json['projectRawJson'], fallback: rawJson),
      userSettingsPath: _string(json['userSettingsPath']),
      userRawJson: _string(json['userRawJson']),
    );
  }

  final WebUISettings webUI;
  final String permissionMode;
  final String settingsPath;
  final String rawJson;
  final String projectSettingsPath;
  final String projectRawJson;
  final String userSettingsPath;
  final String userRawJson;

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

class RuntimeProviderChoice {
  RuntimeProviderChoice({
    required this.id,
    required this.label,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.auth,
    required this.available,
    required this.active,
    required this.detail,
  });

  factory RuntimeProviderChoice.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderChoice(
      id: _string(json['id']),
      label: _string(json['label']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      available:
          json.containsKey('available') ? _bool(json['available']) : true,
      active: _bool(json['active']),
      detail: _string(json['detail']),
    );
  }

  final String id;
  final String label;
  final String provider;
  final String model;
  final String baseUrl;
  final String auth;
  final bool available;
  final bool active;
  final String detail;

  String get displayName => _firstNonEmpty([label, id, provider, 'provider']);

  String get summary {
    final parts = [
      if (provider.trim().isNotEmpty) provider.trim(),
      if (model.trim().isNotEmpty) model.trim(),
      if (auth.trim().isNotEmpty) auth.trim(),
    ];
    return parts.isEmpty ? detail : parts.join(' · ');
  }

  RuntimeProviderChoice copyWith({bool? active}) {
    return RuntimeProviderChoice(
      id: id,
      label: label,
      provider: provider,
      model: model,
      baseUrl: baseUrl,
      auth: auth,
      available: available,
      active: active ?? this.active,
      detail: detail,
    );
  }
}

class RuntimeProviderState {
  RuntimeProviderState({
    required this.id,
    required this.label,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.auth,
    required this.settingsPath,
    required this.contextMax,
  });

  factory RuntimeProviderState.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderState(
      id: _string(json['id']),
      label: _string(json['label']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      settingsPath: _string(json['settingsPath']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String id;
  final String label;
  final String provider;
  final String model;
  final String baseUrl;
  final String auth;
  final String settingsPath;
  final int contextMax;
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

class ChatHistoryMutationResult {
  ChatHistoryMutationResult({required this.archived});

  factory ChatHistoryMutationResult.fromJson(Map<String, dynamic> json) {
    return ChatHistoryMutationResult(
      archived: _int(json['archived'], fallback: _int(json['removed'])),
    );
  }

  final int archived;
}

class ProjectChatConversation {
  ProjectChatConversation({
    required this.chatId,
    required this.title,
    required this.messages,
  });

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
    return ProjectChatConversation(
      chatId: _string(json['chatId']),
      title: _string(json['title'], fallback: 'Chat history'),
      messages: _list(json['messages'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.text.trim().isNotEmpty)
          .toList(),
    );
  }

  final String chatId;
  final String title;
  final List<ProjectChatMessage> messages;

  ChatConversation toChatConversation({
    RuntimeContext? context,
    String workspacePath = '',
  }) {
    final chat = ChatConversation(
      id: chatId,
      title: title.trim().isEmpty ? 'Chat history' : title.trim(),
      workspacePath: workspacePath,
      context: context,
    );
    for (final message in messages) {
      chat.messages.add(message.toChatMessage());
    }
    return chat;
  }
}

class ProjectChatMessage {
  ProjectChatMessage({
    required this.role,
    required this.text,
  });

  factory ProjectChatMessage.fromJson(Map<String, dynamic> json) {
    return ProjectChatMessage(
      role: _string(json['role'], fallback: 'assistant'),
      text: _string(json['text']),
    );
  }

  final String role;
  final String text;

  ChatMessage toChatMessage() {
    if (role.trim().toLowerCase() == 'user') {
      return ChatMessage.user(text);
    }
    return ChatMessage.assistant(text);
  }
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

class RuntimeGitStatus {
  RuntimeGitStatus({
    required this.root,
    required this.currentBranch,
    required this.head,
    required this.upstream,
    required this.ahead,
    required this.behind,
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
    required this.branches,
    required this.reviewComments,
    required this.error,
  });

  factory RuntimeGitStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeGitStatus(
      root: _string(json['root']),
      currentBranch: _string(json['currentBranch']),
      head: _string(json['head']),
      upstream: _string(json['upstream']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      dirty: _bool(json['dirty']),
      changedFiles: _int(json['changedFiles']),
      added: _int(json['added']),
      removed: _int(json['removed']),
      branches: _list(json['branches'])
          .map((item) => RuntimeGitBranch.fromJson(_jsonMap(item)))
          .toList(),
      reviewComments: _list(json['reviewComments'])
          .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
          .toList(),
      error: _string(json['error']),
    );
  }

  factory RuntimeGitStatus.empty({String error = ''}) {
    return RuntimeGitStatus(
      root: '',
      currentBranch: '',
      head: '',
      upstream: '',
      ahead: 0,
      behind: 0,
      dirty: false,
      changedFiles: 0,
      added: 0,
      removed: 0,
      branches: const [],
      reviewComments: const [],
      error: error,
    );
  }

  final String root;
  final String currentBranch;
  final String head;
  final String upstream;
  final int ahead;
  final int behind;
  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
  final List<RuntimeGitBranch> branches;
  final List<GitReviewComment> reviewComments;
  final String error;

  RuntimeGitStatus copyWith({
    List<GitReviewComment>? reviewComments,
    String? error,
  }) {
    return RuntimeGitStatus(
      root: root,
      currentBranch: currentBranch,
      head: head,
      upstream: upstream,
      ahead: ahead,
      behind: behind,
      dirty: dirty,
      changedFiles: changedFiles,
      added: added,
      removed: removed,
      branches: branches,
      reviewComments: reviewComments ?? this.reviewComments,
      error: error ?? this.error,
    );
  }
}

class RuntimeGitBranch {
  RuntimeGitBranch({
    required this.name,
    required this.current,
    required this.remote,
    required this.upstream,
    required this.commit,
    required this.subject,
    required this.ahead,
    required this.behind,
    required this.lastCommit,
  });

  factory RuntimeGitBranch.fromJson(Map<String, dynamic> json) {
    return RuntimeGitBranch(
      name: _string(json['name']),
      current: _bool(json['current']),
      remote: _bool(json['remote']),
      upstream: _string(json['upstream']),
      commit: _string(json['commit']),
      subject: _string(json['subject']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      lastCommit: _string(json['lastCommit']),
    );
  }

  final String name;
  final bool current;
  final bool remote;
  final String upstream;
  final String commit;
  final String subject;
  final int ahead;
  final int behind;
  final String lastCommit;
}

class GitReviewComment {
  GitReviewComment({
    required this.id,
    required this.file,
    required this.line,
    required this.body,
    required this.author,
    required this.state,
    required this.createdAt,
  });

  factory GitReviewComment.fromJson(Map<String, dynamic> json) {
    return GitReviewComment(
      id: _string(json['id']),
      file: _string(json['file']),
      line: _int(json['line']),
      body: _string(json['body']),
      author: _string(json['author']),
      state: _string(json['state']),
      createdAt: _string(json['createdAt']),
    );
  }

  final String id;
  final String file;
  final int line;
  final String body;
  final String author;
  final String state;
  final String createdAt;
}

class GitReviewCommentDraft {
  GitReviewCommentDraft({
    required this.file,
    required this.line,
    required this.body,
  });

  final String file;
  final int line;
  final String body;

  Map<String, Object?> toJson() {
    return {
      'file': file.trim(),
      'line': line,
      'body': body.trim(),
    };
  }
}

Future<RuntimeGitStatus> loadLocalGitStatus(String cwd) async {
  return loadGitStatusWithRunner(
    cwd,
    runGit: runLocalGit,
    readComments: readLocalGitReviewComments,
  );
}

Future<RuntimeGitStatus> loadGitStatusWithRunner(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
  required Future<List<GitReviewComment>> Function(String cwd) readComments,
}) async {
  final workspace = cwd.trim();
  if (workspace.isEmpty) {
    return RuntimeGitStatus.empty(error: 'Git workspace path is empty.');
  }
  String root;
  try {
    root = (await runGit(workspace, ['rev-parse', '--show-toplevel'])).trim();
  } catch (error) {
    return RuntimeGitStatus.empty(error: 'Git workspace unavailable: $error');
  }
  Future<String> optional(List<String> args) async {
    try {
      return await runGit(root, args);
    } catch (_) {
      return '';
    }
  }

  final currentBranch = (await optional(['branch', '--show-current'])).trim();
  final head = (await optional(['rev-parse', '--short', 'HEAD'])).trim();
  final upstream = (await optional([
    'rev-parse',
    '--abbrev-ref',
    '--symbolic-full-name',
    '@{upstream}',
  ]))
      .trim();
  final sync = await loadGitAheadBehind(root, upstream, runGit: runGit);
  final branches = await loadGitBranches(root, currentBranch, runGit: runGit);
  final stats = await _loadGitStats(root, runGit: runGit);
  final comments = await readComments(root);
  return RuntimeGitStatus(
    root: root,
    currentBranch: currentBranch,
    head: head,
    upstream: upstream,
    ahead: sync.ahead,
    behind: sync.behind,
    dirty: stats.dirty,
    changedFiles: stats.changedFiles,
    added: stats.added,
    removed: stats.removed,
    branches: branches,
    reviewComments: comments,
    error: '',
  );
}

Future<String> runLocalGit(String cwd, List<String> args) async {
  final result = await io.Process.run(
    'git',
    args,
    workingDirectory: cwd.trim().isEmpty ? null : cwd.trim(),
  );
  final stdout = result.stdout?.toString() ?? '';
  final stderr = result.stderr?.toString() ?? '';
  if (result.exitCode != 0) {
    final message = stderr.trim().isNotEmpty ? stderr.trim() : stdout.trim();
    throw Exception(message.isEmpty
        ? 'git ${args.join(' ')} failed with exit ${result.exitCode}'
        : message);
  }
  return stdout;
}

Future<String> runLocalGitOptional(String cwd, List<String> args) async {
  try {
    return await runLocalGit(cwd, args);
  } catch (_) {
    return '';
  }
}

typedef GitRunner = Future<String> Function(String cwd, List<String> args);

Future<void> checkoutGitBranchWithRunner(
  String cwd,
  String branch, {
  required GitRunner runGit,
}) async {
  final target = branch.trim();
  if (isUnsafeGitBranchSelection(target)) {
    throw Exception('invalid branch name');
  }
  if (await gitRefExistsWithRunner(cwd, 'refs/heads/$target', runGit: runGit)) {
    await runGit(cwd, ['switch', target]);
    return;
  }
  if (await gitRefExistsWithRunner(
    cwd,
    'refs/remotes/$target',
    runGit: runGit,
  )) {
    final local = remoteTrackingLocalName(target);
    if (local.isEmpty) {
      throw Exception('cannot derive local branch name for $target');
    }
    if (await gitRefExistsWithRunner(
      cwd,
      'refs/heads/$local',
      runGit: runGit,
    )) {
      await runGit(cwd, ['switch', local]);
      return;
    }
    await runGit(cwd, ['switch', '--track', target]);
    return;
  }
  await runGit(cwd, ['switch', target]);
}

Future<bool> gitRefExistsWithRunner(
  String cwd,
  String ref, {
  required GitRunner runGit,
}) async {
  try {
    await runGit(cwd, ['show-ref', '--verify', '--quiet', ref]);
    return true;
  } catch (_) {
    return false;
  }
}

bool isUnsafeGitBranchSelection(String branch) {
  return branch.trim().isEmpty ||
      branch.startsWith('-') ||
      branch.contains('\u0000') ||
      branch.contains('\n') ||
      branch.contains('\r');
}

String remoteTrackingLocalName(String branch) {
  final trimmed = branch.trim();
  final slash = trimmed.indexOf('/');
  if (slash <= 0 || slash == trimmed.length - 1) {
    return '';
  }
  final local = trimmed.substring(slash + 1).trim();
  if (local.isEmpty || local == 'HEAD' || local.endsWith('/HEAD')) {
    return '';
  }
  return local;
}

Future<({int ahead, int behind})> loadGitAheadBehind(
  String cwd,
  String upstream, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  if (upstream.trim().isEmpty) {
    return (ahead: 0, behind: 0);
  }
  var raw = '';
  try {
    raw = await runGit(
      cwd,
      ['rev-list', '--left-right', '--count', '${upstream.trim()}...HEAD'],
    );
  } catch (_) {
    raw = '';
  }
  final fields = raw.trim().split(RegExp(r'\s+'));
  if (fields.length < 2) {
    return (ahead: 0, behind: 0);
  }
  return (
    ahead: int.tryParse(fields[1]) ?? 0,
    behind: int.tryParse(fields[0]) ?? 0,
  );
}

Future<List<RuntimeGitBranch>> loadGitBranches(
  String cwd,
  String currentBranch, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  const format =
      '%(refname:short)%09%(refname)%09%(HEAD)%09%(upstream:short)%09%(objectname:short)%09%(subject)%09%(committerdate:relative)';
  var raw = '';
  try {
    raw = await runGit(cwd, [
      'for-each-ref',
      '--sort=-committerdate',
      '--format=$format',
      'refs/heads',
      'refs/remotes',
    ]);
  } catch (_) {
    raw = '';
  }
  final branches = <RuntimeGitBranch>[];
  final seen = <String>{};
  for (final line in raw.split('\n')) {
    final parts = line.split('\t');
    if (parts.isEmpty) {
      continue;
    }
    final name = parts[0].trim();
    if (name.isEmpty || name.endsWith('/HEAD') || seen.contains(name)) {
      continue;
    }
    seen.add(name);
    final refname = parts.length > 1 ? parts[1].trim() : '';
    final head = parts.length > 2 ? parts[2].trim() : '';
    branches.add(RuntimeGitBranch(
      name: name,
      current: name == currentBranch || head == '*',
      remote: refname.startsWith('refs/remotes/'),
      upstream: parts.length > 3 ? parts[3].trim() : '',
      commit: parts.length > 4 ? parts[4].trim() : '',
      subject: parts.length > 5 ? parts[5].trim() : '',
      ahead: 0,
      behind: 0,
      lastCommit: parts.length > 6 ? parts[6].trim() : '',
    ));
  }
  branches.sort((a, b) {
    if (a.current != b.current) {
      return a.current ? -1 : 1;
    }
    if (a.remote != b.remote) {
      return a.remote ? 1 : -1;
    }
    return a.name.toLowerCase().compareTo(b.name.toLowerCase());
  });
  return branches;
}

Future<_LocalGitStats> _loadGitStats(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  var status = '';
  try {
    status = await runGit(cwd, ['status', '--porcelain=v1']);
  } catch (_) {
    status = '';
  }
  final changed = <String>{};
  for (final rawLine in status.split('\n')) {
    final line = rawLine.trimRight();
    if (line.length < 4) {
      continue;
    }
    var path = line.substring(3).trim();
    final renameIndex = path.indexOf(' -> ');
    if (renameIndex >= 0) {
      path = path.substring(renameIndex + 4).trim();
    }
    if (path.isNotEmpty) {
      changed.add(path);
    }
  }
  var added = 0;
  var removed = 0;
  for (final args in const [
    ['diff', '--numstat', '--'],
    ['diff', '--cached', '--numstat', '--'],
  ]) {
    var raw = '';
    try {
      raw = await runGit(cwd, args);
    } catch (_) {
      raw = '';
    }
    for (final line in raw.split('\n')) {
      final fields = line.split('\t');
      if (fields.length < 3) {
        continue;
      }
      added += int.tryParse(fields[0]) ?? 0;
      removed += int.tryParse(fields[1]) ?? 0;
      final path = fields.sublist(2).join('\t').trim();
      if (path.isNotEmpty) {
        changed.add(path);
      }
    }
  }
  return _LocalGitStats(
    dirty: status.trim().isNotEmpty,
    changedFiles: changed.length,
    added: added,
    removed: removed,
  );
}

Future<List<GitReviewComment>> readLocalGitReviewComments(String cwd) async {
  final file = io.File(localGitReviewCommentsPath(cwd));
  if (!await file.exists()) {
    return const [];
  }
  final raw = await file.readAsString();
  return parseGitReviewCommentsRaw(raw);
}

List<GitReviewComment> parseGitReviewCommentsRaw(String raw) {
  if (raw.trim().isEmpty) {
    return const [];
  }
  final decoded = jsonDecode(raw);
  final values = decoded is List
      ? decoded
      : decoded is Map
          ? _list(decoded['comments'])
          : const <Object?>[];
  final comments = values
      .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
      .where((comment) => comment.body.trim().isNotEmpty)
      .toList();
  comments.sort((a, b) => b.createdAt.compareTo(a.createdAt));
  return comments;
}

Map<String, Object?> gitReviewCommentToJson(GitReviewComment comment) {
  return {
    'id': comment.id,
    'file': comment.file,
    'line': comment.line,
    'body': comment.body,
    'author': comment.author,
    'state': comment.state,
    'createdAt': comment.createdAt,
  };
}

Future<List<GitReviewComment>> appendLocalGitReviewComment(
  String cwd,
  GitReviewCommentDraft draft,
) async {
  final root =
      (await runLocalGit(cwd, ['rev-parse', '--show-toplevel'])).trim();
  final comments = await readLocalGitReviewComments(root);
  final now = DateTime.now().toUtc();
  comments.insert(
    0,
    GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    ),
  );
  final file = io.File(localGitReviewCommentsPath(root));
  await file.parent.create(recursive: true);
  final encoded = const JsonEncoder.withIndent('  ').convert(
    comments.map(gitReviewCommentToJson).toList(),
  );
  await file.writeAsString('$encoded\n');
  return comments;
}

String shellQuote(String value) {
  if (value.isEmpty) {
    return "''";
  }
  return "'${value.replaceAll("'", "'\"'\"'")}'";
}

String localGitReviewCommentsPath(String cwd) {
  final workspace = cwd.trim().isEmpty ? io.Directory.current.path : cwd.trim();
  return '${workspace.replaceAll(RegExp(r'[/\\]+$'), '')}/.tastecode/review-comments.json';
}

class _LocalGitStats {
  const _LocalGitStats({
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
  });

  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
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
  final incomingOutput = incoming.output.trim();
  final incomingStaleTimeout = isStaleToolTimeoutOutput(incoming.output);
  final previousStaleTimeout = isStaleToolTimeoutOutput(previous.output);
  var output = incomingOutput.isNotEmpty ? incoming.output : previous.output;
  var isError = incoming.isError;
  var running = incoming.running;
  if (incomingStaleTimeout &&
      !previousStaleTimeout &&
      previous.output.trim().isNotEmpty) {
    output = previous.output;
    isError = previous.isError;
    running = previous.running;
  } else if (!incoming.isError &&
      incomingOutput.isEmpty &&
      previousStaleTimeout) {
    output = '';
  }
  return RuntimeTool(
    id: incoming.id.isNotEmpty ? incoming.id : previous.id,
    name: incoming.name.isNotEmpty && incoming.name != 'tool'
        ? incoming.name
        : previous.name,
    input: incoming.input.trim().isNotEmpty ? incoming.input : previous.input,
    output: output,
    isError: isError,
    running: running,
  );
}

bool isStaleToolTimeoutOutput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  final parsed = _decodeToolMap(trimmed);
  if (parsed.isNotEmpty) {
    if (_bashOutputLooksFailedDespiteLegacyTimeout(parsed)) {
      return false;
    }
    final reason = _string(parsed['returnCodeInterpretation'],
            fallback: _string(parsed['return_code_interpretation']))
        .trim()
        .toLowerCase();
    return _bool(parsed['interrupted']) && _isLegacyTimeoutReason(reason);
  }
  if (_toolFailureEvidenceTextLooksLikeFailure(trimmed)) {
    return false;
  }
  final lower = trimmed.toLowerCase();
  if (lower.contains('command interrupted: timeout') ||
      lower.contains('command interrupted: idle_timeout') ||
      lower.contains('command exceeded timeout')) {
    return true;
  }
  return false;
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
  RuntimeContext({
    required int used,
    required this.max,
    int? rawUsed,
    bool overLimit = false,
  })  : rawUsed = rawUsed ?? used,
        used = displayContextUsed(used: used, max: max),
        overLimit = overLimit || (max > 0 && used > max);

  factory RuntimeContext.fromJson(Map<String, dynamic> json) {
    final used = _int(json['used']);
    final max = _int(json['max']);
    final rawUsed = _int(json['rawUsed']);
    return RuntimeContext(
      used: used,
      max: max,
      rawUsed: rawUsed > 0 ? rawUsed : null,
      overLimit: _bool(json['overLimit']),
    );
  }

  final int used;
  final int max;
  final int rawUsed;
  final bool overLimit;

  int get displayUsed => used;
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

String normalizeWorkspacePath(String path) {
  final trimmed = path.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final normalized = trimmed.replaceAll(RegExp(r'[/\\]+$'), '');
  if (normalized.isEmpty && trimmed.startsWith('/')) {
    return '/';
  }
  return normalized;
}

Future<int> archiveLocalProjectChatHistoryFiles({
  required String workspacePath,
  String? chatId,
}) async {
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return 0;
  }
  final root = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'sessions'],
  ));
  if (!await root.exists()) {
    return 0;
  }
  final archiveRoot = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'archive', 'sessions'],
  ));
  final targetID = chatId?.trim() ?? '';
  var archived = 0;
  try {
    await for (final entity in root.list(recursive: true, followLinks: false)) {
      if (entity is! io.File || !entity.path.endsWith('.jsonl')) {
        continue;
      }
      final sessionID = chatSessionIDFromPath(entity.path);
      if (targetID.isNotEmpty && sessionID != targetID) {
        continue;
      }
      try {
        final target = await localArchiveTargetFile(
          source: entity,
          sessionsRoot: root,
          archiveRoot: archiveRoot,
        );
        await target.parent.create(recursive: true);
        await moveLocalFile(entity, target);
        archived++;
      } catch (_) {
        // Keep archiving other history files even if one entry cannot be moved.
      }
    }
  } on io.FileSystemException {
    // The desktop app may not have OS permission to enumerate a workspace-local
    // .tastecode/sessions directory (for example macOS sandbox/privacy denial).
    // Local archiving is only a compatibility fallback for older runtimes, so do
    // not surface PathAccessException to the chat UI.
    return archived;
  }
  return archived;
}

Future<io.File> localArchiveTargetFile({
  required io.File source,
  required io.Directory sessionsRoot,
  required io.Directory archiveRoot,
}) async {
  final root = normalizeWorkspacePath(sessionsRoot.path);
  final sourcePath = normalizeWorkspacePath(source.path);
  var relative = '${chatSessionIDFromPath(source.path)}.jsonl';
  final prefix = '$root${io.Platform.pathSeparator}';
  if (sourcePath.startsWith(prefix)) {
    relative = sourcePath.substring(prefix.length);
  }
  final segments = relative.split(RegExp(r'[/\\]+')).where((part) {
    return part.trim().isNotEmpty && part != '.' && part != '..';
  }).toList();
  var target = io.File(joinWorkspacePath(archiveRoot.path, segments));
  if (!await target.exists()) {
    return target;
  }
  final ext = RegExp(r'\.[^.]*$').firstMatch(target.path)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? target.path
      : target.path.substring(0, target.path.length - ext.length);
  final stamp = DateTime.now().microsecondsSinceEpoch;
  var index = 0;
  while (true) {
    final suffix = index == 0 ? '$stamp' : '$stamp-$index';
    target = io.File('$stem-$suffix$ext');
    if (!await target.exists()) {
      return target;
    }
    index++;
  }
}

Future<void> moveLocalFile(io.File source, io.File target) async {
  try {
    await source.rename(target.path);
    return;
  } on io.FileSystemException {
    await source.copy(target.path);
    await source.delete();
  }
}

bool isArchiveFallbackError(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 400 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 400') ||
      text.contains('http 405') ||
      text.contains('method not allowed') ||
      text.contains('action must be');
}

String chatSessionIDFromPath(String path) {
  final base = path.trim().split(RegExp(r'[/\\]+')).last;
  final ext = RegExp(r'\.[^.]*$').firstMatch(base)?.group(0) ?? '';
  return ext.isEmpty
      ? base.trim()
      : base.substring(0, base.length - ext.length);
}

String sanitizeTodoStoreSessionID(String sessionID) {
  final safe = sessionID.trim().replaceAll(RegExp(r'[^A-Za-z0-9_.-]'), '_');
  if (safe.isEmpty || safe == '.' || safe == '..') {
    return 'session';
  }
  return safe;
}

String joinWorkspacePath(String base, Iterable<String> parts) {
  var current = normalizeWorkspacePath(base);
  for (final raw in parts) {
    final part = raw.trim();
    if (part.isEmpty) {
      continue;
    }
    if (current.endsWith('/') || current.endsWith('\\')) {
      current = '$current$part';
    } else {
      current = '$current${io.Platform.pathSeparator}$part';
    }
  }
  return current;
}

bool sameWorkspacePath(String left, String right) {
  final normalizedLeft = normalizeWorkspacePath(left);
  final normalizedRight = normalizeWorkspacePath(right);
  if (normalizedLeft.isEmpty || normalizedRight.isEmpty) {
    return false;
  }
  if (io.Platform.isWindows) {
    return normalizedLeft.toLowerCase() == normalizedRight.toLowerCase();
  }
  return normalizedLeft == normalizedRight;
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
