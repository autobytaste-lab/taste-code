import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:desktop_drop/desktop_drop.dart';
import 'package:file_selector/file_selector.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_wkwebview/webview_flutter_wkwebview.dart';
import 'package:window_manager/window_manager.dart';
import 'package:xterm/xterm.dart';

part 'src/components/conversation.dart';
part 'src/components/sidebar.dart';
part 'src/components/right_sidebar.dart';
part 'src/components/review_panel.dart';
part 'src/components/terminal_panel.dart';
part 'src/components/composer.dart';
part 'src/components/server_control.dart';
part 'src/components/superpower_panel.dart';
part 'src/components/mobile_workspace.dart';
part 'src/domain/right_panel_protocol.dart';
part 'src/domain/browser_preview.dart';
part 'src/domain/presentation_helpers.dart';
part 'src/data/runtime_models.dart';
part 'src/data/mobile_runtime_models.dart';
part 'src/data/ios_push_bridge.dart';

const _defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://192.168.100.214:8765',
);

const _blue = Color(0xff7dd3fc);
const _appBackground = Color(0xff080a0f);
const _surface = Color(0xff090b10);
const _conversationBackground = Color(0xff000000);
const _sidebarBackground = Color(0xff05070b);
const _line = Color(0xff3b4352);
const _text = Color(0xfff2f4f8);
const _conversationText = Color(0xffd6dce7);
const _appFontWeight = FontWeight.w300;
const _appStrongFontWeight = FontWeight.w400;
const _conversationFontWeight = _appFontWeight;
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
const _mobileToolCallFontSize = _assistantBodyFontSize;
const _mobileToolCallDetailFontSize = _assistantBodyFontSize;
const _minLeftSidebarWidth = 220.0;
const _defaultLeftSidebarWidth = 292.0;
const _maxLeftSidebarWidth = 520.0;
const _minRightPanelWidth = 360.0;
const _defaultRightPanelWidth = 560.0;
const _maxRightPanelWidth = 820.0;
const _minTerminalPanelHeight = 240.0;
const _defaultTerminalPanelHeight = 360.0;
const _minTerminalPanelWidth = 420.0;
const _defaultTerminalPanelWidth = double.infinity;
const _reviewDiffFontSize = 12.0;
const _reviewDiffLineHeight = 1.32;
const _permissionModeReadOnly = 'read-only';
const _permissionModeWorkspaceWrite = 'workspace-write';
const _permissionModeDangerFullAccess = 'danger-full-access';
const _mobileBreakpoint = 700.0;
const _tabletBreakpoint = 900.0;
const _desktopReviewBreakpoint = 1180.0;

bool _isAppleMobileDevice(BuildContext context) {
  final platform = Theme.of(context).platform;
  return platform == TargetPlatform.iOS;
}

bool _isMobileLayout(BuildContext context) {
  final size = MediaQuery.sizeOf(context);
  final shortestSide = math.min(size.width, size.height);
  return size.width < _mobileBreakpoint || shortestSide < 600;
}

double _responsiveToolCallFontSize(BuildContext context) {
  return _isMobileLayout(context) ? _mobileToolCallFontSize : _toolCallFontSize;
}

double _responsiveToolCallDetailFontSize(BuildContext context) {
  return _isMobileLayout(context)
      ? _mobileToolCallDetailFontSize
      : _toolCallFontSize;
}

enum TasteCodeUIMode {
  defaultMode,
  gsd,
  superpower,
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
    case TasteCodeUIMode.superpower:
      return 'Superpower';
    case TasteCodeUIMode.gsd:
      return 'GSD';
    case TasteCodeUIMode.defaultMode:
      return 'Default';
  }
}

String tasteCodeUIModeTooltip(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.superpower:
      return 'Switch to default chat mode';
    case TasteCodeUIMode.gsd:
      return 'Switch to Superpower workflow mode';
    case TasteCodeUIMode.defaultMode:
      return 'Switch to GSD Product Builder mode';
  }
}

TasteCodeUIMode toggledTasteCodeUIMode(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.superpower:
      return TasteCodeUIMode.defaultMode;
    case TasteCodeUIMode.gsd:
      return TasteCodeUIMode.superpower;
    case TasteCodeUIMode.defaultMode:
      return TasteCodeUIMode.gsd;
  }
}

String superpowerBootstrapPrompt([String context = '']) {
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/superpower bootstrap';
  }
  return '/superpower bootstrap "${gsdEscapeQuotedArgument(trimmed)}"';
}

String superpowerRunPrompt(String skill, [String context = '']) {
  final normalizedSkill =
      skill.trim().isEmpty ? 'using-superpowers' : skill.trim();
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/superpower run $normalizedSkill';
  }
  return '/superpower run $normalizedSkill "${gsdEscapeQuotedArgument(trimmed)}"';
}

bool isSuperpowerSlashPrompt(String input) {
  final trimmed = input.trim().toLowerCase();
  return trimmed == '/superpower' ||
      trimmed.startsWith('/superpower ') ||
      trimmed == '/superpowers' ||
      trimmed.startsWith('/superpowers ');
}

String superpowerWorkflowPrompt(String action) {
  switch (action) {
    case 'brainstorm':
      return superpowerRunPrompt(
        'brainstorming',
        'Refine this idea into an approved design before implementation.',
      );
    case 'plan':
      return superpowerRunPrompt(
        'writing-plans',
        'Create a detailed implementation plan for the current approved design or requirements.',
      );
    case 'tdd':
      return superpowerRunPrompt(
        'test-driven-development',
        'Implement the next feature or bugfix with a red-green-refactor cycle.',
      );
    case 'debug':
      return superpowerRunPrompt(
        'systematic-debugging',
        'Investigate the issue from symptoms and find the root cause before proposing fixes.',
      );
    case 'review':
      return superpowerRunPrompt(
        'requesting-code-review',
        'Review the current implementation against requirements and changed files.',
      );
    case 'finish':
      return superpowerRunPrompt('finishing-a-development-branch');
    default:
      return superpowerBootstrapPrompt();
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

const _pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const _pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const _sidebarProjectsKey = 'tastecode.sidebarProjects.v1';

TasteCodeApi? _uiErrorReportingApi;
OverlayEntry? _activeToastEntry;
Timer? _activeToastTimer;

Future<void> main() async {
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    final preferences = await SharedPreferences.getInstance();
    final pairedUrl = preferences.getString(_pairedRuntimeUrlKey) ?? '';
    final pairedToken = preferences.getString(_pairedRuntimeTokenKey) ?? '';
    final baseUrl = pairedUrl.trim().isEmpty ? _defaultApiBaseUrl : pairedUrl;
    final hasPairing = pairedToken.trim().isNotEmpty;
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: hasPairing ? pairedToken : null,
    );
    _installTasteCodeUIErrorTracking(api);
    runApp(TasteCodeIosApp(api: api, initiallyPaired: hasPairing));
  }, (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'zone',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
  });
}

void _installTasteCodeUIErrorTracking(TasteCodeApi api) {
  _uiErrorReportingApi = api;
  FlutterError.onError = (details) {
    FlutterError.presentError(details);
    _reportTasteCodeUIError(
      kind: 'flutter',
      message: details.exceptionAsString(),
      stack: details.stack?.toString() ?? '',
      library: details.library ?? '',
      context: details.context?.toDescription() ?? '',
    );
  };
  ui.PlatformDispatcher.instance.onError = (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'platform',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    return true;
  };
}

void _reportTasteCodeUIError({
  required String kind,
  required String message,
  String stack = '',
  String library = '',
  String context = '',
  String chatId = '',
}) {
  final api = _uiErrorReportingApi;
  if (api == null || message.trim().isEmpty) {
    return;
  }
  unawaited(api.reportUIError(
    kind: kind,
    message: message,
    stack: stack,
    library: library,
    context: context,
    chatId: chatId,
  ));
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
            textStyle: const TextStyle(fontWeight: _appFontWeight),
          ),
        ),
        filledButtonTheme: FilledButtonThemeData(
          style: FilledButton.styleFrom(
            textStyle: const TextStyle(fontWeight: _appFontWeight),
          ),
        ),
        outlinedButtonTheme: OutlinedButtonThemeData(
          style: OutlinedButton.styleFrom(
            textStyle: const TextStyle(fontWeight: _appFontWeight),
          ),
        ),
      ),
      home: TasteCodeHome(api: api),
    );
  }
}

class TasteCodeIosApp extends StatelessWidget {
  const TasteCodeIosApp({
    super.key,
    required this.api,
    this.initiallyPaired = false,
  });

  final TasteCodeApi api;
  final bool initiallyPaired;

  @override
  Widget build(BuildContext context) {
    final scheme = ColorScheme.fromSeed(
      seedColor: _yellow,
      brightness: Brightness.dark,
      primary: _yellow,
      surface: const Color(0xff11141b),
    );
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        colorScheme: scheme,
        scaffoldBackgroundColor: _appBackground,
        dividerColor: _line,
        appBarTheme: const AppBarTheme(
          centerTitle: false,
          elevation: 0,
          backgroundColor: _appBackground,
          foregroundColor: _text,
          titleTextStyle: TextStyle(
            color: _text,
            fontSize: 18,
            fontWeight: FontWeight.w600,
          ),
        ),
        navigationBarTheme: NavigationBarThemeData(
          backgroundColor: const Color(0xff0d1118),
          indicatorColor: _softBlue,
          labelTextStyle: WidgetStateProperty.resolveWith(
            (states) => TextStyle(
              color: states.contains(WidgetState.selected) ? _text : _muted,
              fontSize: 11,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
        cardTheme: CardThemeData(
          color: const Color(0xff121722),
          elevation: 0,
          margin: EdgeInsets.zero,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(14),
            side: const BorderSide(color: Color(0x263b4352)),
          ),
        ),
        inputDecorationTheme: InputDecorationTheme(
          filled: true,
          fillColor: const Color(0xff0d1118),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(12),
            borderSide: const BorderSide(color: _line),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(12),
            borderSide: const BorderSide(color: Color(0x663b4352)),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(12),
            borderSide: const BorderSide(color: _yellow),
          ),
        ),
      ),
      home: TasteCodeIosHome(api: api, initiallyPaired: initiallyPaired),
    );
  }
}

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
  int _tabIndex = 0;
  RuntimeSession? _session;
  RuntimeWorkspaceList? _workspaces;
  MobilePushStatus? _pushStatus;
  bool _refreshing = false;
  bool _pairing = false;
  bool _sending = false;
  bool _registeringPush = false;
  String _status = 'Pair your Mac runtime';
  String _errorText = '';
  final _pairUrlController = TextEditingController(text: _defaultApiBaseUrl);
  final _pairCodeController = TextEditingController();
  final _composerController = TextEditingController();
  final _messages = <_IosChatEntry>[];

  RuntimeWorkspaceEntry? get _activeWorkspace {
    final workspaces = _workspaces;
    if (workspaces == null) {
      return null;
    }
    return workspaces.workspace ??
        (workspaces.workspaces.isEmpty ? null : workspaces.workspaces.first);
  }

  @override
  void initState() {
    super.initState();
    _api = widget.api;
    _paired = widget.initiallyPaired || widget.api.pairingToken.isNotEmpty;
    _pairUrlController.text =
        widget.api.baseUrl.isEmpty ? _defaultApiBaseUrl : widget.api.baseUrl;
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
        _status = 'Runtime online';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Runtime offline';
        _errorText = _friendlyError(error);
      });
    } finally {
      if (mounted) {
        setState(() {
          _refreshing = false;
        });
      }
    }
  }

  Future<void> _pairRuntime() async {
    final baseUrl = _pairUrlController.text.trim();
    final code = _pairCodeController.text.trim();
    if (baseUrl.isEmpty || code.isEmpty) {
      setState(() {
        _errorText = 'Enter the runtime URL and pairing code.';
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
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_pairedRuntimeUrlKey, pairedUrl);
      await preferences.setString(_pairedRuntimeTokenKey, verified.token);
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
        _tabIndex = 0;
        _status = 'Runtime paired';
        _messages
          ..clear()
          ..add(_IosChatEntry.assistant(
            'Paired with your Mac runtime. Start a task or review current project state from the tabs below.',
          ));
      });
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
    final preferences = await SharedPreferences.getInstance();
    await preferences.remove(_pairedRuntimeUrlKey);
    await preferences.remove(_pairedRuntimeTokenKey);
    final nextApi = TasteCodeApi(baseUrl: _defaultApiBaseUrl);
    setState(() {
      _api.dispose();
      _api = nextApi;
      _paired = false;
      _tabIndex = 0;
      _session = null;
      _workspaces = null;
      _pushStatus = null;
      _messages.clear();
      _status = 'Pair your Mac runtime';
      _errorText = '';
      _pairUrlController.text = _defaultApiBaseUrl;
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
    _composerController.clear();
    final assistant = _IosChatEntry.assistant('', running: true);
    setState(() {
      _sending = true;
      _errorText = '';
      _status = 'Streaming response';
      _messages
        ..add(_IosChatEntry.user(input))
        ..add(assistant);
    });
    try {
      await for (final event in _api.streamTurn(
        input,
        workspaceRoot: _activeWorkspace?.path,
      )) {
        if (!mounted) {
          return;
        }
        setState(() {
          switch (event.type) {
            case 'text':
              assistant.text += event.text;
              break;
            case 'tool':
              final tool = event.tool;
              if (tool != null) {
                _messages.add(_IosChatEntry.tool(tool));
              }
              break;
            case 'ask':
              final ask = event.ask;
              if (ask != null) {
                _messages.add(_IosChatEntry.ask(ask));
              }
              break;
            case 'done':
              final output = event.result?.output.trim() ?? '';
              if (assistant.text.trim().isEmpty && output.isNotEmpty) {
                assistant.text = output;
              }
              assistant.running = false;
              break;
          }
        });
      }
      if (mounted) {
        setState(() {
          assistant.running = false;
          _status = 'Ready';
        });
        unawaited(_refreshRuntime());
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          assistant.running = false;
          assistant.text = assistant.text.trim().isEmpty
              ? 'Request failed: ${_friendlyError(error)}'
              : assistant.text;
          _status = 'Request failed';
          _errorText = _friendlyError(error);
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
        });
      }
    }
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
      appBar: AppBar(
        title: Text(_titleForTab(_tabIndex)),
        actions: [
          IconButton(
            tooltip: 'Refresh',
            onPressed: _refreshing ? null : _refreshRuntime,
            icon: _refreshing
                ? const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.refresh),
          ),
        ],
      ),
      body: SafeArea(
        child: IndexedStack(
          index: _tabIndex,
          children: [
            _buildChatsPage(),
            _buildProjectsPage(),
            _buildReviewPage(),
            _buildRuntimePage(),
          ],
        ),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tabIndex,
        onDestinationSelected: (index) => setState(() => _tabIndex = index),
        destinations: const [
          NavigationDestination(
            icon: Icon(Icons.chat_bubble_outline),
            selectedIcon: Icon(Icons.chat_bubble),
            label: 'Chats',
          ),
          NavigationDestination(
            icon: Icon(Icons.folder_outlined),
            selectedIcon: Icon(Icons.folder),
            label: 'Projects',
          ),
          NavigationDestination(
            icon: Icon(Icons.rate_review_outlined),
            selectedIcon: Icon(Icons.rate_review),
            label: 'Review',
          ),
          NavigationDestination(
            icon: Icon(Icons.dns_outlined),
            selectedIcon: Icon(Icons.dns),
            label: 'Runtime',
          ),
        ],
      ),
    );
  }

  Widget _buildPairingPage() {
    return ListView(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 28),
      children: [
        const SizedBox(height: 24),
        const Text(
          'TasteCode',
          style: TextStyle(
            color: _text,
            fontSize: 32,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 8),
        const Text(
          'Pair your iPhone with the TasteCode runtime on your Mac.',
          style: TextStyle(color: _muted, fontSize: 15, height: 1.35),
        ),
        const SizedBox(height: 28),
        _IosPanel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              TextField(
                key: const ValueKey('ios-pair-url'),
                controller: _pairUrlController,
                keyboardType: TextInputType.url,
                textInputAction: TextInputAction.next,
                decoration: const InputDecoration(
                  labelText: 'Runtime URL',
                  hintText: 'https://your-runtime.example.com',
                  prefixIcon: Icon(Icons.link),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                key: const ValueKey('ios-pair-code'),
                controller: _pairCodeController,
                keyboardType: TextInputType.number,
                textInputAction: TextInputAction.done,
                onSubmitted: (_) => _pairRuntime(),
                decoration: const InputDecoration(
                  labelText: 'Pairing code',
                  hintText: '123456',
                  prefixIcon: Icon(Icons.pin_outlined),
                ),
              ),
              const SizedBox(height: 16),
              FilledButton.icon(
                key: const ValueKey('ios-pair-button'),
                onPressed: _pairing ? null : _pairRuntime,
                icon: _pairing
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.ios_share),
                label: Text(_pairing ? 'Pairing' : 'Pair Mac Runtime'),
              ),
            ],
          ),
        ),
        if (_errorText.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _IosStatusBanner(text: _errorText, error: true),
        ],
        const SizedBox(height: 18),
        const _IosInfoTile(
          icon: Icons.wifi_tethering,
          title: 'Use Server Control on Mac',
          body:
              'Open the macOS app, start public runtime access, then enter the code shown there.',
        ),
        const SizedBox(height: 10),
        const _IosInfoTile(
          icon: Icons.notifications_active_outlined,
          title: 'Approvals come to your phone',
          body:
              'After pairing, enable push notifications so you can approve runtime requests from iPhone.',
        ),
      ],
    );
  }

  Widget _buildChatsPage() {
    return Column(
      children: [
        if (_errorText.trim().isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 6, 14, 0),
            child: _IosStatusBanner(text: _errorText, error: true),
          ),
        Expanded(
          child: _messages.isEmpty
              ? _IosEmptyState(
                  icon: Icons.chat_bubble_outline,
                  title: 'Start from your iPhone',
                  body:
                      'Send a prompt, approve runtime questions, and review tool activity while your Mac does the heavy work.',
                  actionLabel: 'Refresh runtime',
                  onAction: _refreshRuntime,
                )
              : ListView.builder(
                  keyboardDismissBehavior:
                      ScrollViewKeyboardDismissBehavior.onDrag,
                  padding: const EdgeInsets.fromLTRB(14, 8, 14, 12),
                  itemCount: _messages.length,
                  itemBuilder: (context, index) {
                    final entry = _messages[index];
                    return _IosChatBubble(
                      entry: entry,
                      onAnswer: entry.ask == null
                          ? null
                          : (answer) => _answerAsk(entry.ask!, answer),
                    );
                  },
                ),
        ),
        _buildComposer(),
      ],
    );
  }

  Widget _buildComposer() {
    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 10),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Expanded(
              child: TextField(
                key: const ValueKey('ios-chat-composer'),
                controller: _composerController,
                minLines: 1,
                maxLines: 5,
                textInputAction: TextInputAction.newline,
                decoration: InputDecoration(
                  hintText: _activeWorkspace == null
                      ? 'Ask TasteCode'
                      : 'Ask about ${_activeWorkspace!.name}',
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 14,
                    vertical: 12,
                  ),
                ),
              ),
            ),
            const SizedBox(width: 8),
            IconButton.filled(
              key: const ValueKey('ios-send-button'),
              tooltip: 'Send',
              onPressed: _sending ? null : _sendPrompt,
              icon: _sending
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.arrow_upward),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildProjectsPage() {
    final workspaces =
        _workspaces?.workspaces ?? const <RuntimeWorkspaceEntry>[];
    if (_refreshing && _workspaces == null) {
      return const Center(child: CircularProgressIndicator());
    }
    if (workspaces.isEmpty) {
      return _IosEmptyState(
        icon: Icons.folder_outlined,
        title: 'No projects loaded',
        body:
            'Projects appear here after the paired runtime reports its workspace list.',
        actionLabel: 'Refresh projects',
        onAction: _refreshRuntime,
      );
    }
    return RefreshIndicator(
      onRefresh: _refreshRuntime,
      child: ListView.separated(
        padding: const EdgeInsets.all(14),
        itemCount: workspaces.length,
        separatorBuilder: (_, __) => const SizedBox(height: 10),
        itemBuilder: (context, index) {
          final workspace = workspaces[index];
          final active = workspace.path == _activeWorkspace?.path;
          return _IosPanel(
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              leading: Icon(
                active ? Icons.folder_special : Icons.folder_outlined,
                color: active ? _yellow : _muted,
              ),
              title: Text(
                workspace.name,
                style: const TextStyle(
                  color: _text,
                  fontWeight: FontWeight.w600,
                ),
              ),
              subtitle: Text(
                workspace.path,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: _muted),
              ),
              trailing: active
                  ? const _IosPill(label: 'Active', color: _green)
                  : null,
            ),
          );
        },
      ),
    );
  }

  Widget _buildReviewPage() {
    final reviewEntries = _messages
        .where((entry) =>
            entry.kind == _IosChatEntryKind.tool ||
            entry.kind == _IosChatEntryKind.ask)
        .toList();
    return DefaultTabController(
      length: 4,
      child: Column(
        children: [
          const TabBar(
            isScrollable: false,
            tabs: [
              Tab(text: 'Todos'),
              Tab(text: 'Files'),
              Tab(text: 'Diff'),
              Tab(text: 'Logs'),
            ],
          ),
          Expanded(
            child: TabBarView(
              children: [
                _buildReviewList(
                  title: 'Approvals and todos',
                  entries: reviewEntries
                      .where((entry) => entry.kind == _IosChatEntryKind.ask)
                      .toList(),
                  emptyBody:
                      'Approval requests and runtime questions will collect here.',
                ),
                _buildReviewPlaceholder(
                  Icons.description_outlined,
                  'Changed files',
                  'File review will use runtime diff data in the next slice.',
                ),
                _buildReviewPlaceholder(
                  Icons.difference_outlined,
                  'Diff review',
                  'The iPhone diff view will be read-only and optimized for narrow screens.',
                ),
                _buildReviewList(
                  title: 'Tool output',
                  entries: reviewEntries
                      .where((entry) => entry.kind == _IosChatEntryKind.tool)
                      .toList(),
                  emptyBody:
                      'Tool calls and terminal output from active turns will appear here.',
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildReviewList({
    required String title,
    required List<_IosChatEntry> entries,
    required String emptyBody,
  }) {
    if (entries.isEmpty) {
      return _buildReviewPlaceholder(Icons.inbox_outlined, title, emptyBody);
    }
    return ListView.separated(
      padding: const EdgeInsets.all(14),
      itemCount: entries.length,
      separatorBuilder: (_, __) => const SizedBox(height: 10),
      itemBuilder: (context, index) => _IosChatBubble(
        entry: entries[index],
        onAnswer: entries[index].ask == null
            ? null
            : (answer) => _answerAsk(entries[index].ask!, answer),
      ),
    );
  }

  Widget _buildReviewPlaceholder(IconData icon, String title, String body) {
    return _IosEmptyState(icon: icon, title: title, body: body);
  }

  Widget _buildRuntimePage() {
    final session = _session;
    final push = _pushStatus;
    return RefreshIndicator(
      onRefresh: _refreshRuntime,
      child: ListView(
        padding: const EdgeInsets.all(14),
        children: [
          _IosStatusBanner(
            text: _errorText.trim().isEmpty ? _status : _errorText,
            error: _errorText.trim().isNotEmpty,
          ),
          const SizedBox(height: 12),
          _IosPanel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const _IosSectionTitle('Runtime'),
                _IosMetricRow(label: 'URL', value: _api.baseUrl),
                _IosMetricRow(
                  label: 'Workspace',
                  value: _activeWorkspace?.name ?? 'Not loaded',
                ),
                _IosMetricRow(
                  label: 'Provider',
                  value: session == null
                      ? 'Not loaded'
                      : '${composerProviderLabel(session, 'provider')} / ${composerModelLabel(session)}',
                ),
                _IosMetricRow(
                  label: 'Permission',
                  value: session?.permissionMode ?? 'Unknown',
                ),
                _IosMetricRow(
                  label: 'Context',
                  value: session == null
                      ? 'Unknown'
                      : '${session.contextUsed}/${session.contextMax}',
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),
          _IosPanel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const _IosSectionTitle('Push notifications'),
                _IosMetricRow(
                  label: 'Status',
                  value: push == null
                      ? 'Not checked'
                      : push.registered
                          ? 'Registered'
                          : push.enabled
                              ? 'Needs registration'
                              : 'Disabled',
                ),
                if (push?.relayUrl.trim().isNotEmpty == true)
                  _IosMetricRow(label: 'Relay', value: push!.relayUrl),
                if (push?.lastEvent.trim().isNotEmpty == true)
                  _IosMetricRow(label: 'Last event', value: push!.lastEvent),
                const SizedBox(height: 10),
                FilledButton.icon(
                  onPressed: _registeringPush ? null : _registerPush,
                  icon: _registeringPush
                      ? const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.notifications_active_outlined),
                  label: Text(
                    _registeringPush ? 'Registering' : 'Enable iPhone Push',
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  onPressed: _refreshing ? null : _refreshRuntime,
                  icon: const Icon(Icons.refresh),
                  label: const Text('Refresh'),
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: OutlinedButton.icon(
                  onPressed: _forgetRuntime,
                  icon: const Icon(Icons.logout),
                  label: const Text('Forget'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  String _titleForTab(int index) {
    switch (index) {
      case 1:
        return 'Projects';
      case 2:
        return 'Review';
      case 3:
        return 'Runtime';
      default:
        return 'Chats';
    }
  }

  String _friendlyError(Object error) {
    if (error is TasteCodeApiException) {
      return error.userMessage;
    }
    return error.toString();
  }
}

enum _IosChatEntryKind { user, assistant, tool, ask }

class _IosChatEntry {
  _IosChatEntry._({
    required this.kind,
    this.text = '',
    this.tool,
    this.ask,
    this.running = false,
  });

  factory _IosChatEntry.user(String text) =>
      _IosChatEntry._(kind: _IosChatEntryKind.user, text: text);

  factory _IosChatEntry.assistant(String text, {bool running = false}) =>
      _IosChatEntry._(
        kind: _IosChatEntryKind.assistant,
        text: text,
        running: running,
      );

  factory _IosChatEntry.tool(RuntimeTool tool) =>
      _IosChatEntry._(kind: _IosChatEntryKind.tool, tool: tool);

  factory _IosChatEntry.ask(RuntimeAsk ask) =>
      _IosChatEntry._(kind: _IosChatEntryKind.ask, ask: ask);

  final _IosChatEntryKind kind;
  String text;
  RuntimeTool? tool;
  RuntimeAsk? ask;
  bool running;
}

class _IosChatBubble extends StatelessWidget {
  const _IosChatBubble({required this.entry, this.onAnswer});

  final _IosChatEntry entry;
  final ValueChanged<String>? onAnswer;

  @override
  Widget build(BuildContext context) {
    switch (entry.kind) {
      case _IosChatEntryKind.user:
        return Align(
          alignment: Alignment.centerRight,
          child: Container(
            constraints: BoxConstraints(
              maxWidth: MediaQuery.sizeOf(context).width * 0.82,
            ),
            margin: const EdgeInsets.only(bottom: 10),
            padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 10),
            decoration: BoxDecoration(
              color: const Color(0xff243142),
              borderRadius: BorderRadius.circular(16),
            ),
            child: Text(entry.text, style: const TextStyle(color: _text)),
          ),
        );
      case _IosChatEntryKind.assistant:
        return Align(
          alignment: Alignment.centerLeft,
          child: _IosPanel(
            margin: const EdgeInsets.only(bottom: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (entry.text.trim().isEmpty && entry.running)
                  const Text('Thinking...', style: TextStyle(color: _muted))
                else
                  Text(
                    entry.text,
                    style: const TextStyle(
                      color: _conversationText,
                      height: 1.35,
                    ),
                  ),
                if (entry.running) ...[
                  const SizedBox(height: 8),
                  const LinearProgressIndicator(minHeight: 2),
                ],
              ],
            ),
          ),
        );
      case _IosChatEntryKind.tool:
        final tool = entry.tool!;
        return _IosPanel(
          margin: const EdgeInsets.only(bottom: 10),
          child: ExpansionTile(
            tilePadding: EdgeInsets.zero,
            childrenPadding: EdgeInsets.zero,
            leading: Icon(
              tool.isError ? Icons.error_outline : Icons.build_circle_outlined,
              color: tool.isError ? _red : _yellow,
            ),
            title: Text(
              tool.displayName,
              style: const TextStyle(color: _text, fontSize: 14),
            ),
            subtitle: Text(
              tool.running ? 'Running' : tool.shortOutput,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
            children: [
              Align(
                alignment: Alignment.centerLeft,
                child: SelectableText(
                  tool.output.trim().isEmpty ? 'No output yet' : tool.output,
                  style: const TextStyle(
                    color: _conversationText,
                    fontFamily: 'monospace',
                    fontSize: 12,
                  ),
                ),
              ),
            ],
          ),
        );
      case _IosChatEntryKind.ask:
        final ask = entry.ask!;
        return _IosPanel(
          margin: const EdgeInsets.only(bottom: 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Icon(Icons.touch_app_outlined, color: _yellow),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      ask.answered ? 'Approval sent' : 'Approval needed',
                      style: const TextStyle(
                        color: _text,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                ask.question,
                style: const TextStyle(color: _conversationText, height: 1.35),
              ),
              const SizedBox(height: 12),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final option in ask.options.isEmpty
                      ? const ['Yes', 'No']
                      : ask.options)
                    FilledButton.tonal(
                      onPressed: ask.answered || onAnswer == null
                          ? null
                          : () => onAnswer!(option),
                      child: Text(option),
                    ),
                ],
              ),
              if (ask.error?.trim().isNotEmpty == true) ...[
                const SizedBox(height: 8),
                Text(
                  ask.error!,
                  style: const TextStyle(color: _red, fontSize: 12),
                ),
              ],
            ],
          ),
        );
    }
  }
}

class _IosPanel extends StatelessWidget {
  const _IosPanel({
    required this.child,
    this.margin = EdgeInsets.zero,
  });

  final Widget child;
  final EdgeInsetsGeometry margin;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: margin,
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: child,
      ),
    );
  }
}

class _IosStatusBanner extends StatelessWidget {
  const _IosStatusBanner({required this.text, this.error = false});

  final String text;
  final bool error;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: error ? const Color(0x22ff6b8a) : const Color(0x2283d982),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: error ? _red : _green),
      ),
      child: Text(
        text,
        style: TextStyle(color: error ? _red : _green, fontSize: 13),
      ),
    );
  }
}

class _IosInfoTile extends StatelessWidget {
  const _IosInfoTile({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return _IosPanel(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: _yellow),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: _text,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  body,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 13,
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

class _IosEmptyState extends StatelessWidget {
  const _IosEmptyState({
    required this.icon,
    required this.title,
    required this.body,
    this.actionLabel = '',
    this.onAction,
  });

  final IconData icon;
  final String title;
  final String body;
  final String actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, color: _muted, size: 42),
            const SizedBox(height: 14),
            Text(
              title,
              textAlign: TextAlign.center,
              style: const TextStyle(
                color: _text,
                fontSize: 18,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              body,
              textAlign: TextAlign.center,
              style: const TextStyle(color: _muted, height: 1.35),
            ),
            if (actionLabel.trim().isNotEmpty && onAction != null) ...[
              const SizedBox(height: 16),
              OutlinedButton(onPressed: onAction, child: Text(actionLabel)),
            ],
          ],
        ),
      ),
    );
  }
}

class _IosSectionTitle extends StatelessWidget {
  const _IosSectionTitle(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Text(
        text,
        style: const TextStyle(
          color: _text,
          fontSize: 15,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}

class _IosMetricRow extends StatelessWidget {
  const _IosMetricRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 96,
            child: Text(label, style: const TextStyle(color: _muted)),
          ),
          Expanded(
            child: Text(
              value.trim().isEmpty ? 'Unknown' : value,
              textAlign: TextAlign.right,
              style: const TextStyle(color: _text),
            ),
          ),
        ],
      ),
    );
  }
}

class _IosPill extends StatelessWidget {
  const _IosPill({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.65)),
      ),
      child: Text(
        label,
        style: TextStyle(color: color, fontSize: 11),
      ),
    );
  }
}

TextTheme _tasteCodeTextTheme(TextTheme base) {
  final colored = base.apply(bodyColor: _text, displayColor: _text);
  TextStyle? regular(TextStyle? style, double size) {
    return style?.copyWith(fontWeight: _appFontWeight, fontSize: size);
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

void showTasteCodeToast(
  BuildContext context,
  String message, {
  bool error = false,
}) {
  final text = message.trim();
  if (text.isEmpty || !context.mounted) {
    return;
  }
  final overlay = Overlay.maybeOf(context, rootOverlay: true);
  if (overlay == null) {
    return;
  }
  _activeToastTimer?.cancel();
  _activeToastEntry?.remove();
  _activeToastEntry = OverlayEntry(
    builder: (context) {
      final media = MediaQuery.of(context);
      final compact = media.size.width < _mobileBreakpoint;
      final horizontal = compact ? 14.0 : 18.0;
      return Positioned(
        top: media.padding.top + (compact ? 12 : 14),
        right: horizontal,
        left: compact ? horizontal : null,
        child: IgnorePointer(
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: const Duration(milliseconds: 180),
            curve: Curves.easeOutCubic,
            builder: (context, value, child) {
              return Opacity(
                opacity: value,
                child: Transform.translate(
                  offset: Offset(0, (1 - value) * -8),
                  child: child,
                ),
              );
            },
            child: Material(
              color: Colors.transparent,
              child: Container(
                constraints: BoxConstraints(
                  maxWidth: compact ? double.infinity : 420,
                ),
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                decoration: BoxDecoration(
                  color: const Color(0xf20b0d12),
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(
                    color: error
                        ? const Color(0x88ff6b8a)
                        : const Color(0x443b4352),
                  ),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x66000000),
                      blurRadius: 22,
                      offset: Offset(0, 10),
                    ),
                  ],
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      error
                          ? Icons.error_outline_rounded
                          : Icons.check_circle_outline_rounded,
                      size: 16,
                      color: error ? _red : _green,
                    ),
                    const SizedBox(width: 9),
                    Flexible(
                      child: Text(
                        text,
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _text,
                          fontSize: 12,
                          height: 1.3,
                          fontWeight: _appFontWeight,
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
    },
  );
  overlay.insert(_activeToastEntry!);
  _activeToastTimer = Timer(const Duration(milliseconds: 2600), () {
    _activeToastEntry?.remove();
    _activeToastEntry = null;
    _activeToastTimer = null;
  });
}

class TasteCodeHome extends StatefulWidget {
  const TasteCodeHome({super.key, required this.api});

  final TasteCodeApi api;

  @override
  State<TasteCodeHome> createState() => _TasteCodeHomeState();
}

class _PairedRuntimeResult {
  const _PairedRuntimeResult({
    required this.baseUrl,
    required this.token,
  });

  final String baseUrl;
  final String token;
}

class _PairRuntimeDialog extends StatefulWidget {
  const _PairRuntimeDialog({
    required this.api,
  });

  final TasteCodeApi api;

  @override
  State<_PairRuntimeDialog> createState() => _PairRuntimeDialogState();
}

class _PairRuntimeDialogState extends State<_PairRuntimeDialog> {
  late final TextEditingController _urlController;
  late final TextEditingController _codeController;

  RuntimePairing? _localPairing;
  String _errorText = '';
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _urlController = TextEditingController(text: widget.api.baseUrl);
    _codeController = TextEditingController();
    unawaited(_loadPairing());
  }

  @override
  void dispose() {
    _urlController.dispose();
    _codeController.dispose();
    super.dispose();
  }

  Future<void> _loadPairing() async {
    try {
      final pairing = await widget.api.fetchPairing();
      if (!mounted) {
        return;
      }
      final preferredUrl = _preferredPairingUrl(pairing);
      setState(() {
        _localPairing = pairing;
        if (preferredUrl.trim().isNotEmpty) {
          _urlController.text = preferredUrl;
        }
        _loading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _errorText =
            'Current runtime pairing unavailable: ${_pairingErrorText(error)}';
        _loading = false;
      });
    }
  }

  String _preferredPairingUrl(RuntimePairing pairing) {
    final current = widget.api.baseUrl.trim();
    final base = pairing.baseUrl.trim();
    final public = pairing.publicUrl.trim();
    final currentHost = Uri.tryParse(current)?.host ?? '';
    for (final candidate in [public, base, ...pairing.lanUrls]) {
      final host = Uri.tryParse(candidate.trim())?.host ?? '';
      if (currentHost.isNotEmpty && host == currentHost) {
        return candidate.trim();
      }
    }
    if (public.isNotEmpty) {
      return public;
    }
    if (base.isNotEmpty) {
      return base;
    }
    for (final candidate in pairing.lanUrls) {
      final host = Uri.tryParse(candidate.trim())?.host ?? '';
      if (host.startsWith('192.168.')) {
        return candidate.trim();
      }
    }
    return pairing.lanUrls.isEmpty ? '' : pairing.lanUrls.first.trim();
  }

  String _pairingErrorText(Object error) {
    if (error is TasteCodeApiException) {
      return error.userMessage;
    }
    final text = error.toString();
    final lower = text.toLowerCase();
    if (error is TimeoutException ||
        error is io.SocketException ||
        lower.contains('timed out') ||
        lower.contains('failed host lookup') ||
        lower.contains('connection refused')) {
      return TasteCodeApiException(0, text).userMessage;
    }
    return text;
  }

  Future<void> _pair() async {
    final baseUrl = _urlController.text.trim().replaceAll(
          RegExp(r'/+$'),
          '',
        );
    final code = _codeController.text.trim();
    if (baseUrl.isEmpty || code.isEmpty) {
      setState(() {
        _errorText = 'Enter the Mac runtime URL and pairing code.';
      });
      return;
    }

    setState(() {
      _loading = true;
      _errorText = '';
    });

    TasteCodeApi? nextApi;
    try {
      nextApi = TasteCodeApi(baseUrl: baseUrl);
      final verified = await nextApi.verifyPairing(code);
      final pairedUrl = preferredMobileRuntimeUrl(verified, fallback: baseUrl);
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_pairedRuntimeUrlKey, pairedUrl);
      await preferences.setString(_pairedRuntimeTokenKey, verified.token);
      nextApi.dispose();
      nextApi = null;
      if (!mounted) {
        return;
      }
      FocusManager.instance.primaryFocus?.unfocus();
      Navigator.of(context).pop(_PairedRuntimeResult(
        baseUrl: pairedUrl,
        token: verified.token,
      ));
    } catch (error) {
      nextApi?.dispose();
      if (!mounted) {
        return;
      }
      setState(() {
        _loading = false;
        _errorText = 'Pairing failed: ${_pairingErrorText(error)}';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final pairing = _localPairing;
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('Pair Mac Runtime'),
      content: SizedBox(
        width: 420,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (pairing != null) ...[
              const Text(
                'Code shown by this Mac runtime',
                style: TextStyle(color: _muted, fontSize: 12),
              ),
              const SizedBox(height: 8),
              SelectableText(
                pairing.code,
                style: const TextStyle(
                  color: _yellow,
                  fontSize: 30,
                  letterSpacing: 0,
                  fontWeight: _appStrongFontWeight,
                ),
              ),
              const SizedBox(height: 10),
              SelectableText(
                [
                  if (pairing.publicUrl.trim().isNotEmpty) pairing.publicUrl,
                  if (pairing.lanUrls.isEmpty) pairing.baseUrl,
                  if (pairing.lanUrls.isNotEmpty) ...pairing.lanUrls,
                ].where((value) => value.trim().isNotEmpty).join('\n'),
                style: const TextStyle(color: _muted, fontSize: 12),
              ),
              const Divider(color: _line, height: 28),
            ],
            TextField(
              controller: _urlController,
              decoration: const InputDecoration(
                labelText: 'Mac runtime URL',
                hintText: 'http://192.168.1.20:8765',
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _codeController,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                labelText: 'Pairing code',
              ),
              onSubmitted: (_) => _pair(),
            ),
            if (_errorText.trim().isNotEmpty) ...[
              const SizedBox(height: 12),
              Text(_errorText, style: const TextStyle(color: _red)),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _loading ? null : () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _loading ? null : _pair,
          child: Text(_loading ? 'Checking...' : 'Pair'),
        ),
      ],
    );
  }
}

class _TasteCodeHomeState extends State<TasteCodeHome> {
  final _scaffoldKey = GlobalKey<ScaffoldState>();
  final _inputController = TextEditingController();
  final _sidebarSearchController = TextEditingController();
  final _scrollController = ScrollController();
  final _focusNode = FocusNode();
  final _sidebarSearchFocusNode = FocusNode();
  final _chats = <ChatConversation>[];

  late TasteCodeApi _api;
  late final ConversationStore _conversationStore;
  final _conversationSummariesRevision = ValueNotifier<int>(0);
  RuntimeSession? _session;
  RuntimeSettings? _settings;
  FileEntry? _projectRoot;
  RuntimeDiff? _diff;
  RuntimeGitStatus? _gitStatus;
  final _chatHistoryByWorkspace = <String, List<ProjectChatHistoryItem>>{};
  final _chatHistoryLoadingWorkspaces = <String>{};
  final _hydratingChatIds = <String>{};
  final _chatHydrationErrors = <String, String>{};
  final _expandedProjectPaths = <String>{};
  List<RuntimeProviderChoice> _providerChoices = const [];
  List<String> _modelChoices = const [];
  List<TodoListItem> _workspaceTodos = const [];
  List<SidebarProject> _extraProjects = const [];
  List<PluginSummaryItem> _plugins = const [];
  List<ChatAttachment> _pendingAttachments = const [];
  final _embeddedTerminals = <EmbeddedTerminalSession>[];
  List<RuntimeLogEntry> _developerLogs = const [];
  ProjectSuperpowerState _projectSuperpower =
      const ProjectSuperpowerState.inactive();
  StreamSubscription<ProjectSuperpowerStreamEvent>? _superpowerSubscription;
  bool _superpowerConnected = false;
  bool _superpowerBusy = false;
  List<RuntimeLogSource> _developerLogSources = const [];
  RuntimeLogScope _developerLogScope = RuntimeLogScope.empty();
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
  bool _pluginsPageVisible = false;
  bool _providerLoading = false;
  bool _modelLoading = false;
  bool _attachmentDropActive = false;
  double _leftSidebarWidth = _defaultLeftSidebarWidth;
  double _rightPanelWidth = _defaultRightPanelWidth;
  double _terminalPanelHeight = _defaultTerminalPanelHeight;
  double _terminalPanelWidth = _defaultTerminalPanelWidth;
  String _sidebarSearch = '';
  String _developerLogsError = '';
  String _providerError = '';
  String _modelError = '';
  String _selectedArtifactPath = '';
  String _selectedMarkdownArtifactPath = '';
  String _selectedBrowserTabId = '';
  String _selectedPluginTabId = '';
  Timer? _developerLogsTimer;
  Timer? _turnElapsedTimer;
  Timer? _streamTextFlushTimer;
  Timer? _autoDiffRefreshTimer;
  Timer? _serverStatusTimer;
  final _workforceSubscriptions = <String, StreamSubscription<RuntimeEvent>>{};
  final _workforceReconnectTimers = <String, Timer>{};
  final _pendingAssistantText = <String, StringBuffer>{};
  io.Directory? _uploadRoot;
  bool _scrollToBottomScheduled = false;
  ReviewPanelMode _reviewMode = ReviewPanelMode.todos;
  ReviewDiffScope _reviewDiffScope = ReviewDiffScope.latestTurn;
  bool _todosTabOpen = true;
  bool _reviewTabOpen = true;
  bool _settingsTabOpen = false;
  bool _gsdTabOpen = false;
  bool _superpowerTabOpen = false;
  final _openPluginTabIds = <String>{};
  final _knownPluginTabIds = <String>{};
  final _markdownArtifactTabs = <_MarkdownArtifactTab>[];
  final _browserTabs = <_BrowserPanelTab>[];
  TasteCodeUIMode _uiMode = TasteCodeUIMode.defaultMode;
  bool _serverOnline = false;
  String _serverStatusDetail = 'Checking runtime';

  @override
  void initState() {
    super.initState();
    _api = widget.api;
    _conversationStore = ConversationStore(
      cachePolicy: !kIsWeb && io.Platform.isIOS
          ? ConversationDetailCachePolicy.forMobile()
          : ConversationDetailCachePolicy.forDesktop(),
    );
    _ensureLocalChat(activate: true);
    unawaited(_loadPersistedSidebarProjects());
    _loadSession();
    _startServerStatusPolling();
  }

  ChatConversation get _activeChat {
    if (_chats.isEmpty) {
      return _ensureLocalChat(activate: true);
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
    return _ensureLocalChat(activate: true);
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

  void _notifyConversationSummariesChanged() {
    if (!mounted) {
      return;
    }
    _conversationSummariesRevision.value += 1;
  }

  ChatConversation _ensureLocalChat({required bool activate}) {
    final workspacePath = _workspacePath;
    final reusable = findReusableEmptyChatForWorkspace(_chats, workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      if (activate || _activeChatId.isEmpty) {
        _activeChatId = reusable.id;
        _conversationStore.activateHydrated(reusable);
      }
      return reusable;
    }
    return _createFreshLocalChat(activate: activate);
  }

  ChatConversation _createFreshLocalChat({required bool activate}) {
    final chat = createFreshLocalChat(
      chats: _chats,
      workspacePath: _workspacePath,
      nextId: () => newLocalChatId(_nextChatId++),
      context: freshChatRuntimeContext(_session),
    );
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
      _conversationStore.activateHydrated(chat);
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
    final hasRunningVisibleTurn = _chatById(_activeChatId)?.busy ?? false;
    if (!hasRunningVisibleTurn) {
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
      if (!(_chatById(_activeChatId)?.busy ?? false)) {
        _turnElapsedTimer?.cancel();
        _turnElapsedTimer = null;
        return;
      }
      setState(() {});
    });
  }

  void _startWorkforceSubscription(ChatConversation chat) {
    if (!_chatNeedsWorkforceSubscription(chat)) {
      _syncWorkforceSubscriptions();
      return;
    }
    _startWorkforceSubscriptionForWorkspace(
      normalizeWorkspacePath(chat.workspacePath),
      chatId: chat.id,
    );
  }

  void _startWorkforceSubscriptionForWorkspace(
    String workspacePath, {
    String chatId = '',
  }) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty || _workforceSubscriptions.containsKey(workspace)) {
      return;
    }
    _workforceReconnectTimers.remove(workspace)?.cancel();
    _workforceSubscriptions[workspace] = _api
        .streamWorkforceEvents(
      cwd: workspace,
      chatId: chatId,
    )
        .listen(
      (event) {
        if (!mounted || event.type != 'workforce') {
          return;
        }
        final workforce = event.workforce;
        if (workforce == null) {
          return;
        }
        _applySubscribedWorkforce(workspace, workforce);
      },
      onError: (_) {
        _workforceSubscriptions.remove(workspace);
        _scheduleWorkforceSubscriptionReconnect(workspace);
      },
      onDone: () {
        _workforceSubscriptions.remove(workspace);
        _scheduleWorkforceSubscriptionReconnect(workspace);
      },
    );
  }

  void _scheduleWorkforceSubscriptionReconnect(String workspace) {
    if (!mounted ||
        _workforceReconnectTimers.containsKey(workspace) ||
        !_workspaceHasTrackedWorkforce(workspace)) {
      return;
    }
    _workforceReconnectTimers[workspace] =
        Timer(const Duration(seconds: 2), () {
      _workforceReconnectTimers.remove(workspace);
      if (!mounted || !_workspaceHasTrackedWorkforce(workspace)) {
        return;
      }
      _startWorkforceSubscriptionForWorkspace(workspace);
    });
  }

  void _syncWorkforceSubscriptions() {
    for (final workspace in _workforceSubscriptions.keys.toList()) {
      if (_workspaceHasTrackedWorkforce(workspace)) {
        continue;
      }
      unawaited(_workforceSubscriptions.remove(workspace)?.cancel());
      _workforceReconnectTimers.remove(workspace)?.cancel();
    }
    final trackedWorkspaces = <String>{};
    for (final chat in _chats) {
      if (!_chatNeedsWorkforceSubscription(chat)) {
        continue;
      }
      final workspace = normalizeWorkspacePath(chat.workspacePath);
      if (workspace.isNotEmpty) {
        trackedWorkspaces.add(workspace);
      }
    }
    for (final workspace in trackedWorkspaces) {
      _startWorkforceSubscriptionForWorkspace(workspace);
    }
  }

  bool _workspaceHasTrackedWorkforce(String workspacePath) {
    final workspace = normalizeWorkspacePath(workspacePath);
    return _chats.any((chat) =>
        sameWorkspacePath(chat.workspacePath, workspace) &&
        _chatNeedsWorkforceSubscription(chat));
  }

  bool _chatNeedsWorkforceSubscription(ChatConversation chat) {
    final workforce = chat.activeAssistant?.workforce;
    return workforce != null &&
        !workforce.isEmpty &&
        (chat.busy || workforce.hasActiveAgents);
  }

  void _applySubscribedWorkforce(
    String workspacePath,
    RuntimeWorkforce workforce,
  ) {
    final updates = <ChatConversation, RuntimeWorkforce>{};
    for (final chat in _chats) {
      if (!sameWorkspacePath(chat.workspacePath, workspacePath) ||
          !chatHasWorkforceTracking(chat)) {
        continue;
      }
      final scopedWorkforce = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: workforce,
      );
      if (shouldApplyWorkforceUpdateToChat(
        chat: chat,
        workforce: scopedWorkforce,
      )) {
        updates[chat] = scopedWorkforce;
      }
    }
    if (updates.isEmpty) {
      return;
    }
    final activeUpdates = <ChatConversation, RuntimeWorkforce>{};
    final backgroundUpdates = <ChatConversation, RuntimeWorkforce>{};
    updates.forEach((chat, scopedWorkforce) {
      if (_chatIsActive(chat)) {
        activeUpdates[chat] = scopedWorkforce;
      } else {
        backgroundUpdates[chat] = scopedWorkforce;
      }
    });
    if (backgroundUpdates.isNotEmpty) {
      backgroundUpdates.forEach((chat, scopedWorkforce) {
        final assistant = chat.activeAssistant;
        if (assistant != null) {
          assistant.workforce = scopedWorkforce;
        }
        _updateChatWorkforceStatus(chat, scopedWorkforce);
        _upsertSummaryForChat(chat);
      });
      _notifyConversationSummariesChanged();
    }
    if (activeUpdates.isNotEmpty) {
      setState(() {
        activeUpdates.forEach((chat, scopedWorkforce) {
          final assistant = _ensureAssistantForChat(chat);
          assistant.workforce = scopedWorkforce;
          _updateChatWorkforceStatus(chat, scopedWorkforce);
        });
      });
      for (final chat in activeUpdates.keys) {
        _upsertSummaryForChat(chat);
      }
    }
    _syncWorkforceSubscriptions();
    if (activeUpdates.isNotEmpty) {
      _scrollToBottomIfActive(_activeChat);
    }
  }

  @override
  void dispose() {
    _inputController.dispose();
    _sidebarSearchController.dispose();
    _scrollController.dispose();
    _focusNode.dispose();
    _sidebarSearchFocusNode.dispose();
    _conversationSummariesRevision.dispose();
    _developerLogsTimer?.cancel();
    _turnElapsedTimer?.cancel();
    _streamTextFlushTimer?.cancel();
    _autoDiffRefreshTimer?.cancel();
    _serverStatusTimer?.cancel();
    _superpowerSubscription?.cancel();
    for (final subscription in _workforceSubscriptions.values) {
      unawaited(subscription.cancel());
    }
    for (final timer in _workforceReconnectTimers.values) {
      timer.cancel();
    }
    for (final terminal in _embeddedTerminals) {
      terminal.dispose();
    }
    for (final chat in _chats) {
      unawaited(chat.activeTurnSubscription?.cancel());
    }
    final attachments = <ChatAttachment>[
      ..._pendingAttachments,
      for (final chat in _chats) ...chatTemporaryAttachments(chat),
    ];
    unawaited(deleteTemporaryChatAttachments(attachments));
    final uploadRoot = _uploadRoot;
    if (uploadRoot != null) {
      unawaited(
          uploadRoot.delete(recursive: true).catchError((_) => uploadRoot));
    }
    _api.dispose();
    super.dispose();
  }

  Future<void> _loadSession() async {
    setState(() {
      _status = 'connecting';
    });
    try {
      final session = await _api.fetchSession();
      if (!mounted) {
        return;
      }
      _markServerOnline(session);
      setState(() {
        _session = session;
        if (_activeWorkspacePath.trim().isEmpty) {
          _activeWorkspacePath = normalizeWorkspacePath(session.cwd);
        }
        _expandedProjectPaths
          ..clear()
          ..add(_workspacePath);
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
      unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
      unawaited(_loadWorkspaces());
    } catch (error) {
      if (!mounted) {
        return;
      }
      _markServerOffline(error);
      setState(() {
        _status = 'runtime offline';
        _messages
            .add(ChatMessage.assistant('Runtime connection failed: $error'));
      });
    }
  }

  Future<List<PluginSummaryItem>> _loadPlugins() async {
    final plugins = await _api.fetchPlugins();
    if (!mounted) {
      return plugins;
    }
    setState(() => _applyPluginSummaries(plugins));
    return plugins;
  }

  Future<List<PluginSummaryItem>> _setPluginEnabled(
    String id,
    bool enabled,
  ) async {
    final plugins = await _api.setPluginEnabled(id, enabled);
    if (!mounted) {
      return plugins;
    }
    setState(() => _applyPluginSummaries(plugins));
    return plugins;
  }

  void _applyPluginSummaries(List<PluginSummaryItem> plugins) {
    _plugins = plugins;
    final validKeys = <String>{};
    final defaultOpenKeys = <String>{};
    for (final plugin in plugins) {
      if (!plugin.enabled) {
        continue;
      }
      for (final tab in plugin.ui.rightSidebarTabs) {
        final key = pluginRightSidebarTabKey(plugin, tab);
        validKeys.add(key);
        if (tab.defaultOpen && !_knownPluginTabIds.contains(key)) {
          defaultOpenKeys.add(key);
        }
      }
    }
    _openPluginTabIds
      ..removeWhere((key) => !validKeys.contains(key))
      ..addAll(defaultOpenKeys);
    _knownPluginTabIds
      ..clear()
      ..addAll(validKeys);
    if (!validKeys.contains(_selectedPluginTabId) ||
        !_openPluginTabIds.contains(_selectedPluginTabId)) {
      _selectedPluginTabId =
          _openPluginTabIds.isEmpty ? '' : _openPluginTabIds.first;
    }
    if (_reviewMode == ReviewPanelMode.plugin && _selectedPluginTabId.isEmpty) {
      _selectFirstOpenRightPanelTab();
    }
  }

  void _startServerStatusPolling() {
    _serverStatusTimer?.cancel();
    _serverStatusTimer = Timer.periodic(const Duration(seconds: 4), (_) {
      unawaited(_refreshServerStatus());
    });
    unawaited(_refreshServerStatus());
  }

  Future<void> _refreshServerStatus() async {
    try {
      final session = await _api.fetchSession();
      if (!mounted) {
        return;
      }
      _markServerOnline(session);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _markServerOffline(error);
    }
  }

  void _markServerOnline([RuntimeSession? session]) {
    if (!mounted) {
      return;
    }
    final detail = session == null
        ? 'Runtime connected at ${_api.baseUrl}'
        : 'Runtime connected at ${_api.baseUrl}\n${session.model} via ${session.provider}';
    setState(() {
      _serverOnline = true;
      _serverStatusDetail = detail;
      if (session != null) {
        _session = session;
        _applyRuntimeSuperpowerStatus(session.superpower);
      }
      if (_status == 'runtime offline' || _status == 'reconnecting') {
        _status = _busy ? 'running' : 'ready';
      }
    });
  }

  void _markServerOffline(Object error) {
    if (!mounted) {
      return;
    }
    setState(() {
      _serverOnline = false;
      _serverStatusDetail = 'Runtime unavailable at ${_api.baseUrl}\n$error';
    });
  }

  Future<RuntimeSettings?> _fetchAndApplySettings() async {
    try {
      final settings = await _api.fetchSettings();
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

  Future<TailnetRuntimeStatus> _fetchTailnetStatus() {
    return _api.fetchTailnetStatus();
  }

  Future<List<TailnetDevice>> _fetchTailnetDevices() {
    return _api.fetchTailnetDevices();
  }

  Future<List<TailnetUser>> _fetchTailnetUsers() {
    return _api.fetchTailnetUsers();
  }

  Future<TailnetPolicyPreview> _fetchTailnetPolicyPreview() {
    return _api.fetchTailnetPolicyPreview();
  }

  Future<void> _loadWorkspaces() async {
    try {
      final workspaceList = await _api.fetchWorkspaces();
      if (!mounted) {
        return;
      }
      final runtimeProjects = sidebarProjectsFromRuntimeWorkspaces(
        workspaceList.workspaces,
      );
      final mergedProjects = _mergeSidebarProjectLists(
        runtimeProjects,
        _extraProjects,
      );
      setState(() {
        _extraProjects = mergedProjects;
      });
      unawaited(_persistSidebarProjects(mergedProjects));
    } catch (_) {
      // Workspace registry is optional for older runtimes.
    }
  }

  Future<void> _loadPersistedSidebarProjects() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(_sidebarProjectsKey) ?? '';
      if (raw.trim().isEmpty) {
        return;
      }
      final decoded = jsonDecode(raw);
      if (decoded is! List) {
        return;
      }
      final projects = decoded
          .map((item) => _jsonMap(item))
          .map((item) => SidebarProject(
                name: _string(item['name']),
                path: normalizeWorkspacePath(_string(item['path'])),
              ))
          .where((project) => project.path.trim().isNotEmpty)
          .toList();
      if (!mounted || projects.isEmpty) {
        return;
      }
      setState(() {
        _extraProjects = _mergeSidebarProjectLists(_extraProjects, projects);
      });
    } catch (_) {
      // Ignore malformed local project cache.
    }
  }

  Future<void> _persistSidebarProjects(List<SidebarProject> projects) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final payload = [
        for (final project in projects)
          if (project.path.trim().isNotEmpty)
            {
              'name': project.name,
              'path': normalizeWorkspacePath(project.path),
            },
      ];
      await preferences.setString(_sidebarProjectsKey, jsonEncode(payload));
    } catch (_) {
      // The runtime registry remains the source of truth when preferences fail.
    }
  }

  List<SidebarProject> _mergeSidebarProjectLists(
    Iterable<SidebarProject> primary,
    Iterable<SidebarProject> secondary,
  ) {
    final merged = <SidebarProject>[];
    final seen = <String>{};
    void addProject(SidebarProject project) {
      final path = normalizeWorkspacePath(project.path);
      if (path.isEmpty) {
        return;
      }
      final key = path.toLowerCase();
      if (!seen.add(key)) {
        return;
      }
      merged.add(SidebarProject(
        name: project.name.trim().isEmpty
            ? projectNameFromPath(path, fallback: 'Project')
            : project.name.trim(),
        path: path,
      ));
    }

    for (final project in primary) {
      addProject(project);
    }
    for (final project in secondary) {
      addProject(project);
    }
    return merged;
  }

  Future<void> _loadSettings() async {
    await _fetchAndApplySettings();
  }

  Future<void> _saveRawSettingsJSON(String scope, String rawJson) async {
    setState(() {
      _status = 'saving settings';
    });
    try {
      final settings = await _api.updateRawSettings(rawJson, scope: scope);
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

  Future<void> _saveWorkspaceSettings(WorkspaceSettingsPatch patch) async {
    setState(() {
      _status = 'saving runtime settings';
    });
    try {
      final settings = await _api.updateWorkspaceSettings(patch);
      if (!mounted) {
        return;
      }
      setState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        _status = settings.restartRequired
            ? 'runtime settings saved; restart required'
            : 'runtime settings saved';
      });
      unawaited(_loadProviders());
      unawaited(_loadWorkspacePanels());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'runtime settings failed';
        _messages
            .add(ChatMessage.assistant('Runtime settings save failed: $error'));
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
      final settings = await _api.updatePermissionMode(next);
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
      final providers = await _api.fetchProviders();
      try {
        final fetchedModels = await _api.fetchProviderModels();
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
      if (model == null && choice.canReauthorizeOAuth) {
        await _reauthorizeCodexProvider(choice);
        return;
      }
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
      final provider = await _api.switchProvider(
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

  Future<void> _reauthorizeCodexProvider(RuntimeProviderChoice choice) async {
    setState(() {
      _providerLoading = true;
      _modelLoading = true;
      _providerError = '';
      _modelError = '';
      _status = 'waiting for OAuth';
    });
    try {
      await _api.reauthorizeCodexOAuth();
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'OAuth complete';
      });
      await _loadProviders();
      final refreshed = _providerChoices.firstWhere(
        (candidate) => candidate.id == choice.id,
        orElse: () => choice,
      );
      if (!refreshed.available) {
        setState(() {
          _providerLoading = false;
          _modelLoading = false;
          _status = refreshed.detail.trim().isEmpty
              ? 'OAuth unavailable'
              : refreshed.detail;
        });
        return;
      }
      await _switchProvider(refreshed);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _providerLoading = false;
        _modelLoading = false;
        _providerError = error.toString();
        _status = 'OAuth failed';
        _messages.add(
          ChatMessage.assistant('Codex OAuth failed: $error'),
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
    if (kIsWeb || !io.Platform.isMacOS) {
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
        showTasteCodeToast(
          context,
          'Unable to open System Settings: $result',
          error: true,
        );
      }
    } catch (error) {
      if (mounted) {
        showTasteCodeToast(
          context,
          'Unable to open System Settings: $error',
          error: true,
        );
      }
    }
    return true;
  }

  String _selectedGatewayProjectID() {
    final workspace = _workspacePath;
    return normalizeWorkspacePath(workspace).hashCode.toString();
  }

  Future<void> _loadProjectSuperpower() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    try {
      final state = await _api.fetchProjectSuperpower(projectID);
      if (!mounted) {
        return;
      }
      setState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _superpowerConnected = false;
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_refresh_failed',
          message: 'Superpower refresh failed',
        );
      });
    }
  }

  void _subscribeProjectSuperpower(String projectID) {
    unawaited(_superpowerSubscription?.cancel());
    _superpowerSubscription =
        _api.streamProjectSuperpowerEvents(projectID).listen(
      (event) {
        if (!mounted) {
          return;
        }
        setState(() {
          if (shouldMarkSuperpowerStreamConnected(event)) {
            _superpowerConnected = true;
          }
          final state = event.state;
          if (state != null) {
            _applyProjectSuperpowerState(state);
          }
        });
      },
      onError: (_) {
        if (!mounted) {
          return;
        }
        setState(() => _superpowerConnected = false);
      },
      onDone: () {
        if (!mounted) {
          return;
        }
        setState(() => _superpowerConnected = false);
      },
    );
  }

  Future<void> _startProjectSuperpower(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(
        projectID,
        args: trimmedRequirement,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _rightPanelVisible = true;
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
      unawaited(_submitPrompt(
        trimmedRequirement.isEmpty
            ? superpowerWorkflowPrompt('brainstorm')
            : superpowerRunPrompt('brainstorming', trimmedRequirement),
        displayText: trimmedRequirement.isEmpty
            ? 'Start brainstorming'
            : 'Start brainstorming: $trimmedRequirement',
      ));
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_start_failed',
          message: 'Superpower start failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _startProjectTransformerSuperpower(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty || trimmedRequirement.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(
        projectID,
        skill: 'brainstorming',
        args: trimmedRequirement,
        mode: 'transformer',
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _rightPanelVisible = true;
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_transformer_start_failed',
          message: 'Transformer mode start failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _requestProjectSuperpowerMilestone(String milestone) async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state =
          await _api.requestProjectSuperpowerMilestone(projectID, milestone);
      if (!mounted) {
        return;
      }
      setState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_milestone_failed',
          message: 'Superpower milestone update failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _approveProjectSuperpower() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state = await _api.approveProjectSuperpower(projectID);
      if (!mounted) {
        return;
      }
      setState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_approval_failed',
          message: 'Superpower approval failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _loadWorkspacePanels() async {
    final workspacePath = _workspacePath;
    try {
      final activeChatId = _activeChat.id;
      final files = await _api.fetchFiles(cwd: workspacePath);
      if (!mounted) {
        return;
      }
      if (!sameWorkspacePath(workspacePath, _workspacePath)) {
        setState(() {
          _chatHistoryLoadingWorkspaces
              .remove(normalizeWorkspacePath(workspacePath));
        });
        return;
      }
      setState(() {
        _chatHistoryLoadingWorkspaces
            .add(normalizeWorkspacePath(workspacePath));
      });
      final chatHistory = await _fetchVisibleProjectChatHistory(workspacePath);
      var todos = _workspaceTodos;
      try {
        todos = await _api.fetchTodos(
          chatId: activeChatId,
          cwd: workspacePath,
        );
      } catch (_) {
        // Older web UI bridges may not expose persisted todos yet.
      }
      final diff = await _api.fetchDiff(cwd: workspacePath);
      RuntimeGitStatus? gitStatus = _gitStatus;
      try {
        gitStatus = await _api.fetchGitStatus(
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
      unawaited(_loadProjectSuperpower());
      unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
      setState(() {
        _projectRoot = files;
        _setSavedChatHistoryForWorkspace(workspacePath, chatHistory);
        _workspaceTodos = todos;
        _diff = diff;
        _gitStatus = gitStatus;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _chatHistoryLoadingWorkspaces
            .remove(normalizeWorkspacePath(workspacePath));
        _status = 'workspace panel error';
      });
    }
  }

  Future<List<ProjectChatHistoryItem>> _fetchVisibleProjectChatHistory(
    String workspacePath,
  ) async {
    final history = await _api.fetchProjectChatHistory(cwd: workspacePath);
    return _visibleSavedChatHistoryForWorkspace(workspacePath, history);
  }

  Future<void> _loadProjectChatHistoryForWorkspace(String workspacePath) async {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty ||
        _chatHistoryLoadingWorkspaces.contains(workspace)) {
      return;
    }
    setState(() {
      _chatHistoryLoadingWorkspaces.add(workspace);
    });
    try {
      final history = await _fetchVisibleProjectChatHistory(workspace);
      if (!mounted) {
        return;
      }
      setState(() {
        _setSavedChatHistoryForWorkspace(workspace, history);
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _chatHistoryLoadingWorkspaces.remove(workspace);
        _chatHistoryByWorkspace[workspace] = const [];
      });
    }
  }

  void _setSavedChatHistoryForWorkspace(
    String workspacePath,
    List<ProjectChatHistoryItem> history,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    _chatHistoryByWorkspace[workspace] = history;
    _chatHistoryLoadingWorkspaces.remove(workspace);
  }

  Future<void> _refreshDiff() async {
    try {
      final diff = await _api.fetchDiff(cwd: _workspacePath);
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

  void _scheduleAutoDiffRefresh() {
    _autoDiffRefreshTimer?.cancel();
    _autoDiffRefreshTimer = Timer(const Duration(milliseconds: 450), () {
      _autoDiffRefreshTimer = null;
      if (!mounted) {
        return;
      }
      unawaited(_refreshDiff());
    });
  }

  bool _eventShouldRefreshDiff(RuntimeEvent event) {
    if (event.type == 'done' || event.type == 'error') {
      final summary = event.result?.turnSummary ?? event.turnSummary;
      if (summary?.hasChanges ?? false) {
        return true;
      }
      final result = event.result;
      if (result != null) {
        return result.tools.any(_toolShouldRefreshDiff);
      }
    }
    final tool = event.tool;
    return tool != null && _toolShouldRefreshDiff(tool);
  }

  bool _toolShouldRefreshDiff(RuntimeTool tool) {
    if (tool.running) {
      return false;
    }
    if (extractChangedFileSummaries(tool).isNotEmpty ||
        extractToolRawDiff(tool).trim().isNotEmpty) {
      return true;
    }
    final simple = simplifyToolName(tool.name);
    return simple == 'edit' ||
        simple == 'write' ||
        simple == 'create' ||
        simple == 'update';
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
      final status = await _api.checkoutGitBranch(
        trimmed,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      final diff = await _api.fetchDiff(cwd: workspacePath);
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

  Future<void> _runGitAction(RuntimeGitAction action) async {
    final workspacePath = _workspacePath;
    final label = runtimeGitActionLabel(action).toLowerCase();
    setState(() {
      _status = '$label…';
    });
    try {
      final result = await _api.runGitAction(
        action,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      final diff = await _api.fetchDiff(cwd: workspacePath);
      if (!mounted) {
        return;
      }
      setState(() {
        _gitStatus = result.status;
        _diff = diff;
        _status = runtimeGitActionDoneLabel(action);
      });
      final detail = result.message.trim().isNotEmpty
          ? '${runtimeGitActionDoneLabel(action)}: ${result.message.trim()}'
          : runtimeGitActionDoneLabel(action);
      showTasteCodeToast(context, detail);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = '${runtimeGitActionLabel(action).toLowerCase()} failed';
      });
      showTasteCodeToast(
        context,
        '${runtimeGitActionLabel(action)} failed: $error',
        error: true,
      );
    }
  }

  Future<void> _toggleTurnChangePatch(ChatMessage message) async {
    if (_activeChat.busy) {
      showTasteCodeToast(
        context,
        'Wait for the active turn to finish before changing files.',
        error: true,
      );
      return;
    }
    if (!identical(message, _latestAssistantMessage)) {
      showTasteCodeToast(
        context,
        'Only the latest assistant turn can be changed.',
        error: true,
      );
      return;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: _workspacePath,
              ));
    final patch = buildTurnPatchForApply(
      summary: summary,
      tools: message.tools.values.toList(),
      workspacePath: _workspacePath,
    );
    if (patch.trim().isEmpty) {
      showTasteCodeToast(
        context,
        'No reversible patch is available for the latest turn.',
        error: true,
      );
      return;
    }
    final reverse = !message.turnChangesReverted;
    setState(() {
      message.turnChangeActionRunning = true;
      message.turnChangeActionError = '';
      _status = reverse ? 'undoing latest turn' : 'reapplying latest turn';
    });
    try {
      final workspacePath = _workspacePath;
      final result = await _api.applyGitPatch(
        patch,
        reverse: reverse,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      RuntimeDiff? diff;
      try {
        diff = await _api.fetchDiff(cwd: workspacePath);
      } catch (_) {}
      if (!mounted) {
        return;
      }
      setState(() {
        message.turnChangesReverted = reverse;
        message.turnChangeActionRunning = false;
        message.turnChangeActionError = '';
        _gitStatus = result.status;
        if (diff != null) {
          _diff = diff;
        }
        _reviewDiffScope = ReviewDiffScope.latestTurn;
        _reviewTabOpen = true;
        _status = reverse ? 'latest turn undone' : 'latest turn reapplied';
      });
      showTasteCodeToast(
        context,
        reverse
            ? 'Latest turn changes undone'
            : 'Latest turn changes reapplied',
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      final detail = _turnChangePatchErrorText(error);
      setState(() {
        message.turnChangeActionRunning = false;
        message.turnChangeActionError = detail;
        _status =
            reverse ? 'latest turn undo failed' : 'latest turn reapply failed';
      });
      showTasteCodeToast(
        context,
        reverse
            ? 'Undo latest turn failed: $detail'
            : 'Reapply latest turn failed: $detail',
        error: true,
      );
    }
  }

  String _turnChangePatchErrorText(Object error) {
    if (error is TasteCodeApiException) {
      try {
        final body = _jsonMap(jsonDecode(error.body));
        final message = _string(body['error']).trim();
        if (message.isNotEmpty) {
          return message;
        }
      } catch (_) {}
      return error.userMessage;
    }
    return error.toString();
  }

  Future<void> _refreshTodos() async {
    try {
      final activeChatId = _activeChat.id;
      final todos = await _api.fetchTodos(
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
      final runtimeTerminal = await _api.createTerminal(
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
      await terminal.connect(_api, onExit: (code) {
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

  void _closeTerminal(String id) {
    EmbeddedTerminalSession? closed;
    setState(() {
      final index = _embeddedTerminals.indexWhere((item) => item.id == id);
      if (index < 0) {
        return;
      }
      closed = _embeddedTerminals.removeAt(index);
      if (_activeEmbeddedTerminalId == id) {
        if (_embeddedTerminals.isEmpty) {
          _activeEmbeddedTerminalId = null;
          _terminalVisible = false;
        } else {
          final nextIndex = math.min(index, _embeddedTerminals.length - 1);
          _activeEmbeddedTerminalId = _embeddedTerminals[nextIndex].id;
        }
      }
      _status =
          _embeddedTerminals.isEmpty ? 'terminal closed' : 'terminal closed';
    });
    closed?.dispose();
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
      final chat = _activeChat;
      final snapshot = await _api.fetchLogs(
        limit: 600,
        chatId: chat.id,
        cwd: chat.workspacePath,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _developerLogSources = snapshot.sources;
        _developerLogs = snapshot.lines;
        _developerLogScope = snapshot.scope;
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
    if (kIsWeb) {
      return '';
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
      _pluginsPageVisible = false;
      _createFreshLocalChat(activate: true);
      _workspaceTodos = const [];
    });
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  void _insertPrompt(String prompt) {
    if (_pluginsPageVisible) {
      setState(() {
        _pluginsPageVisible = false;
      });
    }
    _inputController.text = prompt;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    _focusNode.requestFocus();
  }

  Future<void> _submitPrompt(String prompt, {String? displayText}) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty) {
      return;
    }
    if (_pluginsPageVisible) {
      setState(() {
        _pluginsPageVisible = false;
      });
    }
    final display = displayText?.trim();
    if (display != null) {
      if (isSuperpowerSlashPrompt(trimmed)) {
        _activeChat.superpowerBootstrapped = true;
      }
      await _queueInputForActiveChat(
        input: trimmed,
        displayText: display.isEmpty ? 'Start Superpower workflow' : display,
        attachments: const [],
      );
      return;
    }
    _inputController.text = trimmed;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    await _sendCurrentInput();
  }

  Future<void> _submitBrowserElementPrompt(
    String prompt,
    BrowserElementContext context,
  ) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty || !context.hasMinimumSendContext) {
      return;
    }
    final message = formatBrowserElementChatPrompt(
      userRequest: trimmed,
      context: context,
    );
    await _submitPrompt(message);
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
      final existing = _chatById(chatId);
      if (existing != null) {
        setState(() {
          _pluginsPageVisible = false;
          _activeChatId = chatId;
          _conversationStore.activateHydrated(existing);
          _workspaceTodos = const [];
          _chatHydrationErrors.remove(chatId);
        });
        unawaited(_refreshTodos());
        _scrollToBottom(immediate: true);
        _focusNode.requestFocus();
        if (!item.running &&
            !existing.hasLiveWork &&
            !chatId.startsWith('local-')) {
          unawaited(_hydrateProjectChat(item, showLoading: false));
        }
        return;
      }
      unawaited(_hydrateProjectChat(item));
      _focusNode.requestFocus();
      return;
    }
    _insertPrompt(
      'Continue from project chat "${item.title}" and use the current project context.',
    );
  }

  Future<void> _hydrateProjectChat(
    ProjectChatHistoryItem item, {
    bool showLoading = true,
  }) async {
    final chatId = item.chatId.trim();
    if (chatId.isEmpty || _hydratingChatIds.contains(chatId)) {
      return;
    }
    setState(() {
      _pluginsPageVisible = false;
      _hydratingChatIds.add(chatId);
      _chatHydrationErrors.remove(chatId);
      _activeChatId = chatId;
      if (showLoading) {
        _status = 'loading chat';
      }
      _workspaceTodos = const [];
    });
    try {
      final conversation = await _api.fetchProjectChatConversation(
        chatId,
        cwd: _workspacePath,
      );
      if (!mounted) {
        return;
      }
      final detail = ConversationDetail.fromProjectConversation(
        conversation,
        workspacePath: _workspacePath,
        context: freshChatRuntimeContext(_session),
      );
      setState(() {
        _chats.removeWhere((chat) => chat.id == chatId);
        _chats.insert(0, detail.chat);
        _conversationStore.hydrate(detail);
        _activeChatId = chatId;
        _hydratingChatIds.remove(chatId);
        _workspaceTodos = const [];
        _status = 'ready';
      });
      unawaited(_refreshTodos());
      _scrollToBottom();
      _focusNode.requestFocus();
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _hydratingChatIds.remove(chatId);
        if (showLoading) {
          _chatHydrationErrors[chatId] = error.toString();
          _status = 'chat load failed';
        }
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
        final result = await _api.archiveProjectChatHistory(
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
          await _api.archiveAllProjectChatHistory(cwd: _workspacePath);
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
      _setSavedChatHistoryForWorkspace(
        _workspacePath,
        _visibleSavedChatHistoryForWorkspace(
          _workspacePath,
          _savedChatHistoryForWorkspace(_workspacePath),
        ),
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
      _setSavedChatHistoryForWorkspace(
        _workspacePath,
        _visibleSavedChatHistoryForWorkspace(
          _workspacePath,
          _savedChatHistoryForWorkspace(_workspacePath),
        ),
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
    final removedChats = <ChatConversation>[];
    _chats.removeWhere((chat) {
      if (chat.id != chatId ||
          !_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork) {
        return false;
      }
      removed++;
      removedChats.add(chat);
      return true;
    });
    for (final chat in removedChats) {
      _conversationStore.remove(chat.id);
      unawaited(deleteTemporaryChatAttachmentsForChat(chat));
    }
    return removed;
  }

  int _removeLocalChatHistoryForActiveWorkspace() {
    var removed = 0;
    final removedChats = <ChatConversation>[];
    _chats.removeWhere((chat) {
      if (!_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork ||
          chat.isReusableEmptyChat) {
        return false;
      }
      removed++;
      removedChats.add(chat);
      return true;
    });
    for (final chat in removedChats) {
      _conversationStore.remove(chat.id);
      unawaited(deleteTemporaryChatAttachmentsForChat(chat));
    }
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

  List<ProjectChatHistoryItem> _savedChatHistoryForWorkspace(
    String workspacePath,
  ) {
    return _chatHistoryByWorkspace[normalizeWorkspacePath(workspacePath)] ??
        const [];
  }

  void _ensureActiveChatForWorkspace() {
    for (final chat in _chats) {
      if (_chatBelongsToActiveWorkspace(chat)) {
        _activeChatId = chat.id;
        return;
      }
    }
    _ensureLocalChat(activate: true);
  }

  String get _activeChatTitle {
    return _activeChat.resolvedTitle;
  }

  List<ProjectChatHistoryItem> _projectChatHistoryForWorkspace(
    String workspacePath,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final local = _conversationStore.summaries.values
        .where((summary) => sameWorkspacePath(summary.workspacePath, workspace))
        .where((summary) => summary.messageCount > 0 || summary.running)
        .map(ProjectChatHistoryItem.fromSummary)
        .toList();
    final seen = <String>{};
    final merged = <ProjectChatHistoryItem>[];
    final archived = _archivedChatHistoryIdsForWorkspace(workspace);
    for (final item in filterArchivedChatHistory(
      [...local, ..._savedChatHistoryForWorkspace(workspace)],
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

  List<ProjectChatHistoryItem> get _projectChatHistory {
    return _projectChatHistoryForWorkspace(_workspacePath);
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
    return mergeSidebarProjects(
      runtimeWorkspacePath: _runtimeWorkspacePath,
      activeWorkspacePath: _workspacePath,
      savedProjects: _extraProjects,
    );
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
    return latestTurnChangeSummary(
      _activeChat.messages,
      workspacePath: _workspacePath,
    );
  }

  ChatMessage? get _latestAssistantMessage {
    for (final message in _activeChat.messages.reversed) {
      if (message.role == MessageRole.assistant) {
        return message;
      }
    }
    return null;
  }

  TurnChangeSummaryControls? get _latestTurnChangeControls {
    final message = _latestAssistantMessage;
    if (message == null) {
      return null;
    }
    return _turnChangeControlsForMessage(message);
  }

  TurnChangeSummaryControls? _turnChangeControlsForMessage(
    ChatMessage message,
  ) {
    if (_activeChat.busy) {
      return null;
    }
    if (!identical(message, _latestAssistantMessage)) {
      return null;
    }
    if (!message.turnDone) {
      return null;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: _workspacePath,
              ));
    if (!(summary?.hasChanges ?? false)) {
      return null;
    }
    final patch = buildTurnPatchForApply(
      summary: summary,
      tools: message.tools.values.toList(),
      workspacePath: _workspacePath,
    );
    if (patch.trim().isEmpty) {
      return null;
    }
    return TurnChangeSummaryControls(
      reverted: message.turnChangesReverted,
      busy: message.turnChangeActionRunning,
      error: message.turnChangeActionError,
      onPressed: () => unawaited(_toggleTurnChangePatch(message)),
    );
  }

  void _resetRightPanelTabsForWorkspace() {
    _selectedArtifactPath = '';
    _selectedMarkdownArtifactPath = '';
    _selectedBrowserTabId = '';
    _selectedPluginTabId = '';
    _markdownArtifactTabs.clear();
    _browserTabs.clear();
    _openPluginTabIds.clear();
    _knownPluginTabIds.clear();
    _plugins = const [];
    _todosTabOpen = true;
    _reviewTabOpen = true;
    _settingsTabOpen = false;
    _gsdTabOpen = false;
    _superpowerTabOpen = false;
    _reviewMode = ReviewPanelMode.todos;
  }

  bool get _gsdTabAvailable => _uiMode == TasteCodeUIMode.gsd;

  bool get _superpowerTabAvailable =>
      _uiMode == TasteCodeUIMode.superpower || _projectSuperpower.active;

  void _applyProjectSuperpowerState(ProjectSuperpowerState state) {
    _projectSuperpower = applySuperpowerRestState(_projectSuperpower, state);
    if (shouldOpenSuperpowerTabForState(state)) {
      _superpowerTabOpen = true;
      if (_uiMode == TasteCodeUIMode.superpower) {
        _reviewMode = ReviewPanelMode.superpower;
      }
    }
  }

  void _applyRuntimeSuperpowerStatus(RuntimeSuperpowerStatus status) {
    if (!status.active) {
      return;
    }
    _applyProjectSuperpowerState(
      projectSuperpowerStateFromRuntimeStatus(
        status,
        projectId: _selectedGatewayProjectID(),
      ),
    );
  }

  void _selectFirstOpenRightPanelTab() {
    _reviewMode = effectiveReviewPanelMode(
      mode: _reviewMode,
      todosTabOpen: _todosTabOpen,
      reviewTabOpen: _reviewTabOpen,
      settingsTabOpen: _settingsTabOpen,
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
      hasPluginTabs: _openPluginTabIds.isNotEmpty,
      hasMarkdownTabs: _markdownArtifactTabs.isNotEmpty,
      hasBrowserTabs: _browserTabs.isNotEmpty,
      superpowerTabAvailable: _superpowerTabAvailable,
      superpowerTabOpen: _superpowerTabOpen,
    );
    if (_reviewMode == ReviewPanelMode.markdown &&
        _markdownArtifactTabs.isNotEmpty &&
        _selectedMarkdownArtifactPath.isEmpty) {
      _selectedMarkdownArtifactPath = _markdownArtifactTabs.last.reviewPath;
    }
    if (_reviewMode == ReviewPanelMode.browser &&
        _browserTabs.isNotEmpty &&
        _selectedBrowserTabId.isEmpty) {
      _selectedBrowserTabId = _browserTabs.last.id;
    }
    if (_reviewMode == ReviewPanelMode.plugin &&
        _openPluginTabIds.isNotEmpty &&
        !_openPluginTabIds.contains(_selectedPluginTabId)) {
      _selectedPluginTabId = _openPluginTabIds.first;
    }
  }

  void _openSettingsTab() {
    setState(() {
      _settingsTabOpen = true;
      _reviewMode = ReviewPanelMode.settings;
      _rightPanelVisible = true;
    });
    _openMobileRightPanelIfNeeded();
  }

  void _openMobileRightPanelIfNeeded() {
    if (_isMobileLayout(context)) {
      _scaffoldKey.currentState?.openEndDrawer();
    }
  }

  void _handleRightPanelCommand(RightPanelCommand command) {
    unawaited(_executeRightPanelCommand(command));
  }

  Future<RightPanelCommandResult> _executeRightPanelCommand(
    RightPanelCommand command,
  ) async {
    final commandId = command.commandId;
    final validationError = validateRightPanelCommand(command);
    if (validationError.isNotEmpty) {
      return RightPanelCommandResult.failed(
        commandId: commandId,
        message: validationError,
      );
    }
    switch (command.type) {
      case RightPanelCommandType.openUrl:
        final url = command.payloadString('url');
        final tab = _showBrowserInRightPanel(url);
        if (tab == null) {
          return RightPanelCommandResult.failed(
            commandId: commandId,
            message: 'URL cannot be opened in the right panel',
          );
        }
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened browser tab: ${tab.title}',
          selectedCapabilityId: 'browser',
          openedTabId: tab.id,
        );
      case RightPanelCommandType.openArtifact:
        final path = command.payloadString('path');
        final preferredSurface = command.payloadString('preferredSurface');
        if (preferredSurface == 'browser' || isBrowserPreviewableTarget(path)) {
          final tab = _showBrowserInRightPanel(path);
          if (tab != null) {
            return RightPanelCommandResult.ok(
              commandId: commandId,
              message: 'Opened browser tab: ${tab.title}',
              selectedCapabilityId: 'browser',
              openedTabId: tab.id,
            );
          }
        }
        final capabilityId = _showArtifactInReview(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened artifact: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.openMarkdown:
        final path = command.payloadString('path');
        final capabilityId = _showArtifactInReview(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened markdown artifact: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.showReviewFile:
        final path = command.payloadString('path');
        final capabilityId = _showArtifactInReview(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened review file: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.openTab:
      case RightPanelCommandType.focusTab:
        final capabilityId = command.payloadString('capabilityId');
        final tabId = command.payloadString('tabId');
        final opened = _openRightPanelCapability(capabilityId, tabId: tabId);
        if (!opened) {
          return RightPanelCommandResult.failed(
            commandId: commandId,
            message: 'Unknown right-panel capability: $capabilityId',
          );
        }
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened right-panel tab: $capabilityId',
          selectedCapabilityId: capabilityId,
          openedTabId: tabId,
        );
      case RightPanelCommandType.showSettingsSection:
        _openRightPanelCapability('settings');
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened settings',
          selectedCapabilityId: 'settings',
        );
      case RightPanelCommandType.refreshPanel:
        await _refreshDiff();
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Right panel refreshed',
          selectedCapabilityId: _rightPanelCapabilityIdForMode(_reviewMode),
        );
      case RightPanelCommandType.startSuperpower:
        final requirement = command.payloadString('requirement');
        await _startProjectSuperpower(requirement);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Started Superpower workflow',
          selectedCapabilityId: 'superpower',
        );
      case RightPanelCommandType.runPluginAction:
        final result =
            await _executePluginRightPanelCommand(commandId, command);
        return result;
      case RightPanelCommandType.closeTab:
        return RightPanelCommandResult.failed(
          commandId: commandId,
          message: 'close_tab is not implemented yet',
        );
      case RightPanelCommandType.unknown:
        return RightPanelCommandResult.failed(
          commandId: commandId,
          message:
              validationError.isEmpty ? 'unsupported command' : validationError,
        );
    }
  }

  bool _openRightPanelCapability(String capabilityId, {String tabId = ''}) {
    final id = capabilityId.trim();
    if (id.isEmpty) {
      return false;
    }
    setState(() {
      switch (id) {
        case 'todos':
          _todosTabOpen = true;
          _reviewMode = ReviewPanelMode.todos;
          break;
        case 'review':
          _reviewTabOpen = true;
          _reviewMode = ReviewPanelMode.review;
          break;
        case 'settings':
          _settingsTabOpen = true;
          _reviewMode = ReviewPanelMode.settings;
          break;
        case 'gsd':
          _gsdTabOpen = true;
          _reviewMode = ReviewPanelMode.gsd;
          break;
        case 'superpower':
          _superpowerTabOpen = true;
          _reviewMode = ReviewPanelMode.superpower;
          break;
        case 'browser':
          if (tabId.trim().isNotEmpty) {
            _selectedBrowserTabId = tabId.trim();
          } else if (_browserTabs.isNotEmpty) {
            _selectedBrowserTabId = _browserTabs.last.id;
          }
          _reviewMode = ReviewPanelMode.browser;
          break;
        case 'markdown':
          if (tabId.trim().isNotEmpty) {
            _selectedMarkdownArtifactPath = tabId.trim();
          } else if (_markdownArtifactTabs.isNotEmpty) {
            _selectedMarkdownArtifactPath =
                _markdownArtifactTabs.last.reviewPath;
          }
          _reviewMode = ReviewPanelMode.markdown;
          break;
        case 'plugin':
          if (tabId.trim().isNotEmpty) {
            _openPluginTabIds.add(tabId.trim());
            _selectedPluginTabId = tabId.trim();
          } else if (_openPluginTabIds.isNotEmpty) {
            _selectedPluginTabId = _openPluginTabIds.first;
          }
          _reviewMode = ReviewPanelMode.plugin;
          break;
        default:
          return;
      }
      _rightPanelVisible = true;
    });
    final opened = id == 'todos' ||
        id == 'review' ||
        id == 'settings' ||
        id == 'gsd' ||
        id == 'superpower' ||
        (id == 'browser' && _browserTabs.isNotEmpty) ||
        (id == 'markdown' && _markdownArtifactTabs.isNotEmpty) ||
        (id == 'plugin' && _selectedPluginTabId.isNotEmpty);
    if (opened) {
      _openMobileRightPanelIfNeeded();
    }
    return opened;
  }

  String _rightPanelCapabilityIdForMode(ReviewPanelMode mode) {
    switch (mode) {
      case ReviewPanelMode.todos:
        return 'todos';
      case ReviewPanelMode.review:
        return 'review';
      case ReviewPanelMode.settings:
        return 'settings';
      case ReviewPanelMode.gsd:
        return 'gsd';
      case ReviewPanelMode.markdown:
        return 'markdown';
      case ReviewPanelMode.browser:
        return 'browser';
      case ReviewPanelMode.superpower:
        return 'superpower';
      case ReviewPanelMode.plugin:
        return 'plugin';
    }
  }

  Future<RightPanelCommandResult> _executePluginRightPanelCommand(
    String commandId,
    RightPanelCommand command,
  ) async {
    final pluginId = command.payloadString('pluginId');
    final tabId = command.payloadString('tabId');
    final actionId = command.payloadString('actionId');
    final input = command.payloadString('input');
    for (final plugin in _plugins) {
      if (!plugin.enabled || plugin.id != pluginId) {
        continue;
      }
      for (final tab in plugin.ui.rightSidebarTabs) {
        if (tab.id != tabId) {
          continue;
        }
        for (final action in tab.actions) {
          if (action.id != actionId) {
            continue;
          }
          final key = pluginRightSidebarTabKey(plugin, tab);
          _selectPluginSidebarTab(key);
          await _runPluginSidebarAction(plugin, tab, action, input);
          return RightPanelCommandResult.ok(
            commandId: commandId,
            message: 'Ran plugin action: ${action.label}',
            selectedCapabilityId: 'plugin',
            openedTabId: key,
          );
        }
      }
    }
    return RightPanelCommandResult.failed(
      commandId: commandId,
      message: 'Unknown plugin right-panel action',
    );
  }

  void _selectPluginSidebarTab(String key) {
    if (key.trim().isEmpty) {
      return;
    }
    setState(() {
      _openPluginTabIds.add(key);
      _selectedPluginTabId = key;
      _reviewMode = ReviewPanelMode.plugin;
      _rightPanelVisible = true;
    });
  }

  void _closePluginSidebarTab(String key) {
    setState(() {
      _openPluginTabIds.remove(key);
      if (_selectedPluginTabId == key) {
        _selectedPluginTabId =
            _openPluginTabIds.isEmpty ? '' : _openPluginTabIds.first;
      }
      if (_reviewMode == ReviewPanelMode.plugin &&
          !_openPluginTabIds.contains(_selectedPluginTabId)) {
        _selectFirstOpenRightPanelTab();
      }
    });
  }

  void _restorePluginSidebarTab(String key) {
    if (key.trim().isEmpty) {
      return;
    }
    setState(() {
      _openPluginTabIds.add(key);
      _selectedPluginTabId = key;
      _reviewMode = ReviewPanelMode.plugin;
      _rightPanelVisible = true;
    });
  }

  Future<void> _runPluginSidebarAction(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) {
    final prompt = pluginSidebarActionPrompt(
      plugin: plugin,
      tab: tab,
      action: action,
      input: input,
    );
    final display = action.label.trim().isEmpty
        ? '${plugin.name} action'
        : '${plugin.name}: ${action.label}';
    return _submitPrompt(prompt, displayText: display);
  }

  void _toggleProjectHistory(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty) {
      return;
    }
    final opening = !_expandedProjectPaths.contains(path);
    setState(() {
      if (opening) {
        _expandedProjectPaths.add(path);
      } else {
        _expandedProjectPaths.remove(path);
      }
    });
    if (opening) {
      unawaited(_loadProjectChatHistoryForWorkspace(path));
    }
  }

  Future<void> _openAddProjectDialog() async {
    final project = await showDialog<SidebarProject>(
      context: context,
      builder: (context) => _AddProjectDialog(
        validateLocalPath: _api.pairingToken.trim().isEmpty,
      ),
    );
    if (project == null || project.path.trim().isEmpty || !mounted) {
      return;
    }
    final normalizedProject = SidebarProject(
      name: project.name,
      path: normalizeWorkspacePath(project.path),
    );
    setState(() {
      _status = 'saving project';
    });
    RuntimeWorkspaceList workspaceList;
    try {
      workspaceList = await _api.addWorkspace(
        name: normalizedProject.name,
        path: normalizedProject.path,
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      if (!isWorkspaceRegistryUnavailable(error)) {
        setState(() {
          _status = 'project add failed';
          _messages.add(ChatMessage.assistant('Add project failed: $error'));
        });
        return;
      }
      final fallbackWorkspace = RuntimeWorkspaceEntry(
        name: normalizedProject.name,
        path: normalizedProject.path,
      );
      workspaceList = RuntimeWorkspaceList(
        workspace: fallbackWorkspace,
        workspaces: [
          fallbackWorkspace,
          for (final item in _extraProjects)
            if (!sameWorkspacePath(item.path, normalizedProject.path))
              RuntimeWorkspaceEntry(name: item.name, path: item.path),
        ],
      );
    }
    if (!mounted) {
      return;
    }
    final savedProjects = sidebarProjectsFromRuntimeWorkspaces(
      workspaceList.workspaces,
    );
    final mergedSavedProjects = _mergeSidebarProjectLists(
      savedProjects,
      _extraProjects,
    );
    final selectedProject = workspaceList.workspace == null
        ? normalizedProject
        : SidebarProject(
            name: workspaceList.workspace!.name,
            path: normalizeWorkspacePath(workspaceList.workspace!.path),
          );
    setState(() {
      _pluginsPageVisible = false;
      _extraProjects = mergedSavedProjects;
      _activeWorkspacePath = selectedProject.path;
      _expandedProjectPaths
        ..clear()
        ..add(normalizeWorkspacePath(selectedProject.path));
      _workspaceTodos = const [];
      _resetRightPanelTabsForWorkspace();
      _diff = null;
      _gitStatus = null;
      _projectSuperpower = const ProjectSuperpowerState.inactive();
      _superpowerTabOpen = false;
      if (_reviewMode == ReviewPanelMode.superpower) {
        _selectFirstOpenRightPanelTab();
      }
      _superpowerConnected = false;
      _status = 'project opened';
      _ensureLocalChat(activate: true);
    });
    unawaited(_persistSidebarProjects(mergedSavedProjects));
    unawaited(_loadWorkspacePanels());
    _focusNode.requestFocus();
  }

  void _closeSidebarProject(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty) {
      return;
    }
    final remainingProjects = _mergeSidebarProjectLists(
      _extraProjects.where((item) => !sameWorkspacePath(item.path, path)),
      const <SidebarProject>[],
    );
    final closingActive = sameWorkspacePath(path, _workspacePath);
    setState(() {
      _extraProjects = remainingProjects;
      _expandedProjectPaths.remove(path);
      _chatHistoryByWorkspace.remove(path);
      _chatHistoryLoadingWorkspaces.remove(path);
      if (closingActive) {
        _pluginsPageVisible = false;
        _activeWorkspacePath = '';
        _workspaceTodos = const [];
        _resetRightPanelTabsForWorkspace();
        _diff = null;
        _gitStatus = null;
        _projectSuperpower = const ProjectSuperpowerState.inactive();
        _superpowerTabOpen = false;
        if (_reviewMode == ReviewPanelMode.superpower) {
          _selectFirstOpenRightPanelTab();
        }
        _superpowerConnected = false;
        _ensureLocalChat(activate: true);
      }
      _status = closingActive ? 'project closed' : 'project removed';
    });
    unawaited(_persistSidebarProjects(remainingProjects));
    unawaited(_removeWorkspaceFromRegistry(path, remainingProjects));
    if (closingActive) {
      unawaited(_loadWorkspacePanels());
    }
    _focusNode.requestFocus();
  }

  Future<void> _removeWorkspaceFromRegistry(
    String path,
    List<SidebarProject> fallbackProjects,
  ) async {
    try {
      final workspaceList = await _api.removeWorkspace(path: path);
      if (!mounted) {
        return;
      }
      final savedProjects = sidebarProjectsFromRuntimeWorkspaces(
        workspaceList.workspaces,
      );
      setState(() {
        _extraProjects = _mergeSidebarProjectLists(
          savedProjects,
          _extraProjects.where((item) => !sameWorkspacePath(item.path, path)),
        );
      });
      unawaited(_persistSidebarProjects(_extraProjects));
    } catch (_) {
      // Older runtimes may not support deleting workspaces yet; keep the
      // project closed locally and rely on preferences for this UI session.
      unawaited(_persistSidebarProjects(fallbackProjects));
    }
  }

  void _openSidebarProject(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (sameWorkspacePath(path, _workspacePath)) {
      _toggleProjectHistory(project);
      return;
    }
    setState(() {
      _pluginsPageVisible = false;
      _activeWorkspacePath = path;
      _expandedProjectPaths
        ..clear()
        ..add(path);
      _workspaceTodos = const [];
      _resetRightPanelTabsForWorkspace();
      _diff = null;
      _gitStatus = null;
      _projectSuperpower = const ProjectSuperpowerState.inactive();
      _superpowerTabOpen = false;
      if (_reviewMode == ReviewPanelMode.superpower) {
        _selectFirstOpenRightPanelTab();
      }
      _superpowerConnected = false;
      _status = 'workspace selected';
      _ensureLocalChat(activate: true);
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
    if (kIsWeb) {
      setState(() {
        _status = 'reveal unavailable on web';
        _messages.add(ChatMessage.assistant(
          'Opening local project folders is unavailable in the web app.',
        ));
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

  Future<void> _openPluginsPage() async {
    setState(() {
      _pluginsPageVisible = true;
      _status = 'plugins';
    });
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
    if (kIsWeb) {
      throw UnsupportedError(
          'Uploading local file paths is unavailable on web');
    }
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
      await _api.stopTurn(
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
    final rawInput = composePromptWithAttachments(typedInput, attachments);
    if (isSuperpowerSlashPrompt(rawInput)) {
      chat.superpowerBootstrapped = true;
    }
    await _queueInputForActiveChat(
      input: rawInput,
      displayText: typedInput,
      attachments: attachments,
    );
  }

  Future<void> _queueInputForActiveChat({
    required String input,
    required String displayText,
    required List<ChatAttachment> attachments,
  }) async {
    final chat = _activeChat;
    final queued = QueuedChatInput(
      id: _nextQueuedInputId++,
      input: input,
      displayText: displayText,
      attachments: attachments,
    );
    _inputController.clear();
    setState(() {
      _pluginsPageVisible = false;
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
      _mutateChatAndSummary(chat, () {
        chat.queuedInputs = [queued, ...chat.queuedInputs];
        chat.status = '${chat.queuedInputs.length} queued';
      });
      return;
    }
    final user = ChatMessage.user(
      visibleQueuedInputText(queued),
      attachments: queued.attachments,
    );
    final assistant = ChatMessage.assistant('', turnDone: false);
    _mutateChatAndSummary(chat, () {
      chat.busy = true;
      chat.status = 'running';
      chat.stopRequested = false;
      chat.activeTurnSubscription = null;
      chat.activeTurnDone = null;
      chat.activeInput = queued.input;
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
      subscription = _streamTurnWithConnectionRetry(chat, queued).listen(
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
      _mutateChatAndSummary(chat, () {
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
      _reportTasteCodeUIError(
        kind: 'turn_stream',
        message: error.toString(),
        chatId: chat.id,
        context: 'streamTurn',
      );
      _flushPendingAssistantText(chat: chat);
      _mutateChatAndSummary(chat, () {
        final assistant = _ensureAssistantForChat(chat);
        assistant.appendText('\nError: $error');
        assistant.markTurnDone();
        chat.status = 'error';
      });
      _scrollToBottomIfActive(chat);
    } finally {
      if (mounted) {
        QueuedChatInput? nextQueued;
        _flushPendingAssistantText(chat: chat);
        _mutateChatAndSummary(chat, () {
          final stopped = chat.stopRequested;
          chat.activeTurnSubscription = null;
          chat.activeTurnDone = null;
          chat.activeInput = '';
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
        if (_chatIsActive(chat)) {
          unawaited(_refreshTodos());
        }
        if (nextQueued != null) {
          unawaited(_runQueuedInputForChat(chat, nextQueued!));
        } else if (_chatIsActive(chat)) {
          _focusNode.requestFocus();
        }
      }
    }
  }

  Stream<RuntimeEvent> _streamTurnWithConnectionRetry(
    ChatConversation chat,
    QueuedChatInput queued,
  ) async* {
    const maxAttempts = 5;
    var attempt = 0;
    while (true) {
      var receivedEvent = false;
      try {
        await for (final event in _api.streamTurn(
          queued.input,
          chatId: chat.id,
          workspaceRoot: chat.workspacePath,
        )) {
          receivedEvent = true;
          if (!_serverOnline) {
            _markServerOnline();
          }
          yield event;
        }
        return;
      } catch (error) {
        if (chat.stopRequested ||
            receivedEvent ||
            !isTasteCodeConnectionError(error) ||
            attempt >= maxAttempts - 1) {
          rethrow;
        }
        attempt += 1;
        _markServerOffline(error);
        if (mounted) {
          _mutateChatAndSummary(chat, () {
            chat.status = 'reconnecting $attempt/$maxAttempts';
            if (_chatIsActive(chat)) {
              _status = 'reconnecting';
            }
          });
        }
        await _waitForServerReconnect(attempt);
      }
    }
  }

  Future<void> _waitForServerReconnect(int attempt) async {
    final baseDelay = Duration(milliseconds: math.min(750 * attempt, 3000));
    await Future<void>.delayed(baseDelay);
    for (var probe = 0; probe < 4; probe += 1) {
      if (!mounted) {
        return;
      }
      try {
        final session = await _api.fetchSession();
        if (!mounted) {
          return;
        }
        _markServerOnline(session);
        return;
      } catch (error) {
        _markServerOffline(error);
        await Future<void>.delayed(const Duration(seconds: 1));
      }
    }
  }

  bool _chatIsActive(ChatConversation chat) => chat.id == _activeChatId;

  void _applyBackgroundTextToSummary(ChatConversation chat, String text) {
    if (_conversationStore.summaryFor(chat.id) == null) {
      _upsertSummaryForChat(chat);
    }
    _conversationStore.applyBackgroundText(chat.id, text);
    _notifyConversationSummariesChanged();
  }

  void _upsertSummaryForChat(ChatConversation chat, {bool notify = false}) {
    _conversationStore.upsertSummary(
      ConversationSummary.fromChat(
        chat,
        active: _chatIsActive(chat),
      ).copyWith(hydrated: _conversationStore.detailFor(chat.id) != null),
    );
    if (notify) {
      _notifyConversationSummariesChanged();
    }
  }

  ConversationSummary _summaryForChat(ChatConversation chat) {
    return _conversationStore.summaryFor(chat.id) ??
        ConversationSummary.fromChat(
          chat,
          active: _chatIsActive(chat),
        ).copyWith(hydrated: _conversationStore.detailFor(chat.id) != null);
  }

  void _mutateChatAndSummary(ChatConversation chat, VoidCallback mutate) {
    if (_chatIsActive(chat)) {
      setState(mutate);
      _upsertSummaryForChat(chat);
      return;
    }
    mutate();
    _upsertSummaryForChat(chat, notify: true);
  }

  void _applyInactiveEventToSummary(ChatConversation chat, RuntimeEvent event) {
    var summary = _summaryForChat(chat).copyWith(
      active: false,
      hydrated: _conversationStore.detailFor(chat.id) != null,
    );

    ConversationSummary withStatus(
      String status, {
      bool? running,
      bool? waiting,
      String? preview,
      int? toolCount,
    }) {
      chat.status = status;
      return summary.copyWith(
        status: status,
        running: running,
        waiting: waiting,
        preview: preview,
        toolCount: toolCount,
        updatedAt: DateTime.now(),
      );
    }

    switch (event.type) {
      case 'queued':
        summary = withStatus(
          'queued behind active turn',
          running: true,
          waiting: false,
        );
        break;
      case 'start':
        summary = withStatus('running', running: true, waiting: false);
        break;
      case 'tool':
        final toolCount = math.max(summary.toolCount, chat.toolFeed.length);
        summary = withStatus(
          'using tools',
          running: true,
          waiting: false,
          toolCount: math.max(toolCount, 1),
        );
        break;
      case 'ask':
        final ask = event.ask;
        if (ask != null) {
          _ensureAssistantForChat(chat).appendAsk(ask);
        }
        summary = withStatus('waiting', running: true, waiting: true);
        break;
      case 'token_speed':
        summary = withStatus('running', running: true, waiting: false);
        break;
      case 'compaction':
        summary = withStatus(
          'compacting context',
          running: true,
          waiting: false,
          preview: '[context compacted]',
        );
        break;
      case 'workforce':
        summary = withStatus('workforce active', running: true, waiting: false);
        break;
      case 'heartbeat':
        summary = summary.copyWith(
          running: true,
          status: summary.status.trim().isEmpty ? 'running' : summary.status,
          updatedAt: DateTime.now(),
        );
        break;
      case 'ui_error_summary':
        summary = withStatus('ui errors captured', running: true);
        break;
      case 'ui_command':
        summary = withStatus('panel action ready', running: true);
        break;
      case 'error':
        _applyInactiveErrorEventToChat(chat, event);
        summary = ConversationSummary.fromChat(chat, active: false).copyWith(
          hydrated: _conversationStore.detailFor(chat.id) != null,
          running: false,
          status: 'error',
        );
        break;
      case 'done':
        _applyInactiveDoneEventToChat(chat, event);
        summary = ConversationSummary.fromChat(chat, active: false).copyWith(
          hydrated: _conversationStore.detailFor(chat.id) != null,
          running: false,
          status: 'ready',
        );
        break;
      case 'context':
      case 'provider':
      case 'superpower_state_changed':
        break;
    }

    _conversationStore.upsertSummary(summary);
    _notifyConversationSummariesChanged();
    if ((event.type == 'done' || event.type == 'error') &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
  }

  void _applyInactiveDoneEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final assistant = _ensureAssistantForChat(chat);
    assistant.turnSummary = event.turnSummary ?? assistant.turnSummary;
    final result = event.result;
    if (result != null) {
      if (assistant.text.trim().isEmpty && result.output.trim().isNotEmpty) {
        final output = isUnknownSuperpowerCommandOutput(
          activeInput: chat.activeInput,
          output: result.output,
        )
            ? superpowerBackendCompatibilityMessage()
            : result.output;
        assistant.insertTextBeforeToolsWhenEmpty(output);
      }
      for (final tool in result.tools) {
        assistant.upsertTool(tool);
        _upsertToolFeedForChat(chat, tool);
      }
      assistant.turnSummary = result.turnSummary ?? assistant.turnSummary;
      chat.context = result.context;
    }
    assistant.markTurnDone();
    chat.status = 'ready';
  }

  void _applyInactiveErrorEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final assistant = _ensureAssistantForChat(chat);
    final result = event.result;
    if (result?.output.trim().isNotEmpty ?? false) {
      assistant.insertTextBeforeToolsWhenEmpty(result!.output);
    }
    assistant.appendText('\nError: ${event.error}');
    assistant.markTurnDone();
    assistant.turnSummary =
        result?.turnSummary ?? event.turnSummary ?? assistant.turnSummary;
    if (result?.context != null) {
      chat.context = result!.context;
    }
    chat.status = 'error';
  }

  void _applyEventToChat(ChatConversation chat, RuntimeEvent event) {
    if (event.type == 'text') {
      _queueAssistantText(chat, event.text);
      return;
    }
    _flushPendingAssistantText(chat: chat);
    if (!mounted) {
      return;
    }
    if (!_chatIsActive(chat)) {
      _applyInactiveEventToSummary(chat, event);
      return;
    }
    if (event.type == 'ui_command') {
      final command = event.uiCommand;
      if (command == null) {
        _appendRightPanelCommandResultToChat(
          chat,
          const RightPanelCommandResult(
            commandId: '',
            ok: false,
            message: 'missing UI command payload',
          ),
        );
        return;
      }
      unawaited(_executeRightPanelCommandForChat(chat, command));
      return;
    }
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
        case 'superpower_state_changed':
          final superpower = event.superpower;
          final session = _session;
          if (superpower != null && session != null) {
            _session = session.copyWith(superpower: superpower);
            _applyRuntimeSuperpowerStatus(superpower);
            chat.status =
                superpower.active ? superpower.label : 'superpower inactive';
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
            final scopedWorkforce = scopedWorkforceForChatUpdate(
              chat: chat,
              workforce: workforce,
            );
            if (!shouldApplyStreamedWorkforceToChat(
              chat: chat,
              workforce: scopedWorkforce,
            )) {
              break;
            }
            final assistant = _ensureAssistantForChat(chat);
            assistant.workforce = scopedWorkforce;
            _startWorkforceSubscription(chat);
            _updateChatWorkforceStatus(chat, scopedWorkforce);
          }
          break;
        case 'heartbeat':
          if (chat.status.trim().isEmpty) {
            chat.status = 'running';
          }
          break;
        case 'ui_error_summary':
          final summary = event.uiErrors;
          if (summary != null) {
            final assistant = _ensureAssistantForChat(chat);
            assistant.appendText(formatRuntimeUIErrorSummary(summary));
            chat.status = 'ui errors captured';
          }
          break;
        case 'error':
          final assistant = _ensureAssistantForChat(chat);
          if (event.result?.output.trim().isNotEmpty ?? false) {
            assistant.insertTextBeforeToolsWhenEmpty(event.result!.output);
          }
          assistant.appendText('\nError: ${event.error}');
          assistant.markTurnDone();
          assistant.turnSummary = event.result?.turnSummary ??
              event.turnSummary ??
              assistant.turnSummary;
          if (event.result?.context != null) {
            chat.context = event.result!.context;
          }
          chat.status = 'error';
          break;
        case 'done':
          final assistant = _ensureAssistantForChat(chat);
          assistant.turnSummary = event.turnSummary ?? assistant.turnSummary;
          final result = event.result;
          if (result != null) {
            if (assistant.text.trim().isEmpty &&
                result.output.trim().isNotEmpty) {
              final output = isUnknownSuperpowerCommandOutput(
                activeInput: chat.activeInput,
                output: result.output,
              )
                  ? superpowerBackendCompatibilityMessage()
                  : result.output;
              assistant.insertTextBeforeToolsWhenEmpty(output);
            }
            for (final tool in result.tools) {
              assistant.upsertTool(tool);
              _upsertToolFeedForChat(chat, tool);
            }
            assistant.turnSummary = result.turnSummary ?? assistant.turnSummary;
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
    _upsertSummaryForChat(chat);
    if (_eventShouldRefreshDiff(event)) {
      setState(() {
        _reviewDiffScope = ReviewDiffScope.latestTurn;
        _reviewTabOpen = true;
        _reviewMode = ReviewPanelMode.review;
      });
      _scheduleAutoDiffRefresh();
    }
    _scrollToBottomIfActive(chat);
  }

  Future<void> _executeRightPanelCommandForChat(
    ChatConversation chat,
    RightPanelCommand command,
  ) async {
    final result = await _executeRightPanelCommand(command);
    if (!mounted) {
      return;
    }
    _appendRightPanelCommandResultToChat(chat, result);
  }

  void _appendRightPanelCommandResultToChat(
    ChatConversation chat,
    RightPanelCommandResult result,
  ) {
    final message = result.ok
        ? result.message.trim()
        : 'Could not run panel command: ${result.message.trim()}';
    if (message.isEmpty) {
      return;
    }
    setState(() {
      _ensureAssistantForChat(chat).appendText('\n[$message]\n');
      if (!result.ok) {
        chat.status = 'ui command failed';
      }
    });
    _upsertSummaryForChat(chat);
    _scrollToBottomIfActive(chat);
  }

  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    if (!_chatIsActive(chat)) {
      _applyBackgroundTextToSummary(chat, text);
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
      await _api.answerAsk(ask.id, trimmed);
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

  void _updateChatWorkforceStatus(
    ChatConversation chat,
    RuntimeWorkforce workforce,
  ) {
    if (chat.status == 'error' || chat.status == 'stopped') {
      return;
    }
    final count = workforce.totalAgents;
    if (count <= 0) {
      return;
    }
    if (workforce.failedAgents > 0) {
      chat.status = 'workforce ${workforce.failedAgents}/$count failed';
      return;
    }
    chat.status = workforce.hasActiveAgents
        ? 'workforce $count active'
        : 'workforce $count done';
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
      showTasteCodeToast(context, 'No conversation to copy');
      return;
    }
    await Clipboard.setData(ClipboardData(text: transcript));
    if (!mounted) {
      return;
    }
    showTasteCodeToast(context, '${chat.messageCount} messages copied');
  }

  Future<void> _showPairRuntimeDialog() async {
    if (!mounted) {
      return;
    }

    final result = await showDialog<_PairedRuntimeResult>(
      context: context,
      builder: (context) => _PairRuntimeDialog(api: _api),
    );
    if (!mounted || result == null) {
      return;
    }

    final oldApi = _api;
    final pairedApi = TasteCodeApi(
      baseUrl: result.baseUrl,
      pairingToken: result.token,
    );
    setState(() {
      _api = pairedApi;
      _session = null;
      _status = 'paired runtime';
      _chats.clear();
      _conversationStore.clear();
      _activeChatId = '';
      _activeWorkspacePath = '';
      _extraProjects = const [];
      _ensureLocalChat(activate: true);
    });
    oldApi.dispose();
    unawaited(_loadSession());
    unawaited(_loadWorkspaces());
    showTasteCodeToast(context, 'Paired with ${result.baseUrl}');
  }

  Future<void> _showServerControlDialog() async {
    if (!mounted) {
      return;
    }
    await showDialog<void>(
      context: context,
      builder: (context) => _ServerControlDialog(
        api: _api,
        workspacePath: _workspacePath,
        onPairRuntime: () {
          Navigator.of(context).pop();
          unawaited(_showPairRuntimeDialog());
        },
        onRuntimeAuthToken: (token) {
          final oldApi = _api;
          final nextApi = TasteCodeApi(
            baseUrl: oldApi.baseUrl,
            pairingToken: oldApi.pairingToken,
            runtimeAuthToken: token.trim(),
          );
          setState(() {
            _api = nextApi;
          });
          oldApi.dispose();
        },
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final showPluginsPage = _pluginsPageVisible;
    final showNewChatLanding = !showPluginsPage && _messages.isEmpty;
    final mobileLayout = _isMobileLayout(context);
    final mobilePadding = MediaQuery.paddingOf(context);
    final appleMobile = _isAppleMobileDevice(context);
    final titleBarInset =
        !kIsWeb && !mobileLayout && io.Platform.isMacOS ? 72.0 : 0.0;
    return Scaffold(
      key: _scaffoldKey,
      drawerEnableOpenDragGesture: mobileLayout,
      endDrawerEnableOpenDragGesture: mobileLayout,
      drawer: mobileLayout ? _buildMobileProjectDrawer() : null,
      endDrawer: mobileLayout ? _buildMobileReviewDrawer() : null,
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            _Header(
              title: showPluginsPage ? 'Plugins' : _activeChatTitle,
              projectName: _projectName,
              diff: _diff,
              status: _status,
              superpower: _session?.superpower,
              serverOnline: _serverOnline,
              serverStatusDetail: _serverStatusDetail,
              leftSidebarVisible: mobileLayout || _leftSidebarVisible,
              rightPanelVisible: mobileLayout || _rightPanelVisible,
              terminalVisible: !mobileLayout && _terminalVisible,
              developerLogsVisible: _developerLogsVisible,
              titleBarInset: titleBarInset,
              uiMode: _uiMode,
              mobileLayout: mobileLayout,
              onToggleMode: () {
                setState(() {
                  _uiMode = toggledTasteCodeUIMode(_uiMode);
                  _status = switch (_uiMode) {
                    TasteCodeUIMode.gsd => 'gsd mode',
                    TasteCodeUIMode.superpower => 'superpower mode',
                    TasteCodeUIMode.defaultMode => 'default mode',
                  };
                  if (_uiMode == TasteCodeUIMode.gsd) {
                    _rightPanelVisible = true;
                    _gsdTabOpen = true;
                    _reviewMode = ReviewPanelMode.gsd;
                  } else if (_uiMode == TasteCodeUIMode.superpower) {
                    _rightPanelVisible = true;
                    _superpowerTabOpen = true;
                    _reviewMode = ReviewPanelMode.superpower;
                  }
                });
                if (_uiMode == TasteCodeUIMode.superpower) {
                  unawaited(_loadProjectSuperpower());
                }
              },
              onToggleLeftSidebar: () {
                if (mobileLayout) {
                  _scaffoldKey.currentState?.openDrawer();
                  return;
                }
                setState(() {
                  _leftSidebarVisible = !_leftSidebarVisible;
                });
              },
              onToggleReviewPanel: () {
                if (mobileLayout) {
                  _scaffoldKey.currentState?.openEndDrawer();
                  return;
                }
                setState(() {
                  _rightPanelVisible = !_rightPanelVisible;
                });
              },
              onNewChat: _startNewLocalChat,
              onRefreshWorkspace: _loadWorkspacePanels,
              onPrepareCommit: () => _insertPrompt(
                'Review the current workspace changes and prepare a concise commit summary.',
              ),
              onRunGitAction: (action) => unawaited(_runGitAction(action)),
              onCopyConversation: _copyActiveChatConversation,
              onToggleTerminal: () {
                if (mobileLayout) {
                  _openMobileTerminalSheet();
                  return;
                }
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
                if (mobileLayout) {
                  _openMobileDeveloperLogsSheet();
                  return;
                }
                _setDeveloperLogsVisible(!_developerLogsVisible);
              },
              onOpenServerControl: _showServerControlDialog,
              onPairRuntime: _showPairRuntimeDialog,
            ),
            Expanded(
              child: LayoutBuilder(
                builder: (context, constraints) {
                  final showLeft = !mobileLayout &&
                      constraints.maxWidth >= _tabletBreakpoint &&
                      _leftSidebarVisible;
                  final showRight = !showPluginsPage &&
                      !mobileLayout &&
                      constraints.maxWidth >= _desktopReviewBreakpoint &&
                      _rightPanelVisible;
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
                  final maxTerminalWidth = constraints.maxWidth;
                  final minTerminalWidth =
                      math.min(_minTerminalPanelWidth, maxTerminalWidth);
                  final terminalWidth = _terminalPanelWidth
                      .clamp(minTerminalWidth, maxTerminalWidth)
                      .toDouble();
                  final contentBottomPadding = mobileLayout
                      ? math.max(
                          appleMobile ? 10.0 : 8.0,
                          mobilePadding.bottom,
                        )
                      : 0.0;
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
                                      child: _buildProjectSidebar(),
                                    ),
                                  if (showLeft)
                                    _SidebarResizeHandle(
                                      showInactiveLine: false,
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
                                              : showPluginsPage
                                                  ? _buildPluginsPage()
                                                  : _buildConversation(),
                                        ),
                                        if (!showNewChatLanding &&
                                            !showPluginsPage)
                                          _buildComposer(
                                            padding: mobileLayout
                                                ? EdgeInsets.fromLTRB(
                                                    14,
                                                    8,
                                                    14,
                                                    contentBottomPadding + 10,
                                                  )
                                                : const EdgeInsets.fromLTRB(
                                                    28,
                                                    8,
                                                    28,
                                                    20,
                                                  ),
                                            mobileLayout: mobileLayout,
                                          ),
                                        if (mobileLayout &&
                                            !appleMobile &&
                                            !showPluginsPage)
                                          _MobileWorkspaceSections(
                                            projectPanel:
                                                _buildProjectSidebar(),
                                            reviewPanel: _buildReviewPanel(),
                                            terminalPanel: _TerminalPanel(
                                              terminals: _embeddedTerminals,
                                              activeTerminalId:
                                                  _activeEmbeddedTerminal?.id,
                                              onSelectTerminal: (id) {
                                                setState(() {
                                                  _activeEmbeddedTerminalId =
                                                      id;
                                                });
                                              },
                                              onCreateTerminal: _createTerminal,
                                              onCloseTerminal: _closeTerminal,
                                              onClear:
                                                  _clearActiveTerminalHistory,
                                              onResizeHeight: (_) {},
                                              readOnly: true,
                                            ),
                                          ),
                                      ],
                                    ),
                                  ),
                                  if (showRight)
                                    _SidebarResizeHandle(
                                      showInactiveLine: false,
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
                                      child: _buildReviewPanel(),
                                    ),
                                ],
                              ),
                            ),
                            if (!mobileLayout && _developerLogsVisible)
                              Positioned(
                                left: 16,
                                right: 16,
                                bottom: 16,
                                height: terminalHeight,
                                child: _DeveloperLogsPanel(
                                  logs: _developerLogs,
                                  sources: _developerLogSources,
                                  scope: _developerLogScope,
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
                      if (!mobileLayout && _terminalVisible)
                        Align(
                          alignment: Alignment.bottomRight,
                          child: SizedBox(
                            height: terminalHeight,
                            width: terminalWidth,
                            child: Row(
                              children: [
                                _SidebarResizeHandle(
                                  onDragDelta: (delta) {
                                    setState(() {
                                      final currentWidth =
                                          terminalWidth.isFinite
                                              ? terminalWidth
                                              : maxTerminalWidth;
                                      _terminalPanelWidth =
                                          (currentWidth - delta)
                                              .clamp(minTerminalWidth,
                                                  maxTerminalWidth)
                                              .toDouble();
                                    });
                                  },
                                  onReset: () {
                                    setState(() {
                                      _terminalPanelWidth = maxTerminalWidth;
                                    });
                                  },
                                ),
                                Expanded(
                                  child: _TerminalPanel(
                                    terminals: _embeddedTerminals,
                                    activeTerminalId:
                                        _activeEmbeddedTerminal?.id,
                                    onSelectTerminal: (id) {
                                      setState(() {
                                        _activeEmbeddedTerminalId = id;
                                      });
                                    },
                                    onCreateTerminal: _createTerminal,
                                    onCloseTerminal: _closeTerminal,
                                    onClear: _clearActiveTerminalHistory,
                                    onResizeHeight: (deltaY) {
                                      setState(() {
                                        _terminalPanelHeight =
                                            (_terminalPanelHeight - deltaY)
                                                .clamp(minTerminalHeight,
                                                    maxTerminalHeight)
                                                .toDouble();
                                      });
                                    },
                                  ),
                                ),
                              ],
                            ),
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

  Widget _buildProjectSidebar() {
    return ValueListenableBuilder<int>(
      valueListenable: _conversationSummariesRevision,
      builder: (context, _, __) => _buildProjectSidebarContent(),
    );
  }

  Widget _buildProjectSidebarContent() {
    return _ProjectSidebar(
      projects: _sidebarProjects,
      historyByWorkspace: {
        for (final project in _sidebarProjects)
          normalizeWorkspacePath(project.path):
              _projectChatHistoryForWorkspace(project.path),
      },
      expandedProjectPaths: _expandedProjectPaths,
      historyLoadingWorkspaces: _chatHistoryLoadingWorkspaces,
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
      onCloseProject: _closeSidebarProject,
      onToggleProjectHistory: _toggleProjectHistory,
      onOpenHistory: _openProjectHistory,
      onArchiveHistory: _archiveProjectChatHistory,
      onArchiveAllHistory: _archiveAllProjectChatHistory,
      onOpenSettings: _openSettingsTab,
      onOpenPlugins: _openPluginsPage,
      onRefresh: _loadWorkspacePanels,
      settings: _settings,
    );
  }

  Widget _buildPluginsPage() {
    return _PluginMarketplacePage(
      plugins: List.unmodifiable(_plugins),
      onRefresh: _loadPlugins,
      onSetEnabled: _setPluginEnabled,
      onReturnToChat: () {
        setState(() {
          _pluginsPageVisible = false;
          _status = _busy ? 'running' : 'ready';
        });
        _focusNode.requestFocus();
      },
    );
  }

  Widget _buildReviewPanel() {
    return _ReviewPanel(
      diff: _diff,
      todos: _visibleTodos,
      latestTurnSummary: _latestTurnChangeSummary,
      latestTurnChangeControls: _latestTurnChangeControls,
      selectedArtifactPath: _selectedArtifactPath,
      selectedMarkdownArtifactPath: _selectedMarkdownArtifactPath,
      markdownTabs: List.unmodifiable(_markdownArtifactTabs),
      browserTabs: List.unmodifiable(_browserTabs),
      selectedBrowserTabId: _selectedBrowserTabId,
      plugins: List.unmodifiable(_plugins),
      openPluginTabIds: Set.unmodifiable(_openPluginTabIds),
      selectedPluginTabId: _selectedPluginTabId,
      mode: _reviewMode,
      reviewDiffScope: _reviewDiffScope,
      todosTabOpen: _todosTabOpen,
      reviewTabOpen: _reviewTabOpen,
      settingsTabOpen: _settingsTabOpen,
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
      projectName: _projectName,
      workspacePath: _workspacePath,
      projectRoot: _projectRoot,
      settings: _settings,
      permissionMode: _activePermissionMode,
      onReloadSettings: _fetchAndApplySettings,
      onFetchTailnetStatus: _fetchTailnetStatus,
      onFetchTailnetDevices: _fetchTailnetDevices,
      onFetchTailnetUsers: _fetchTailnetUsers,
      onFetchTailnetPolicyPreview: _fetchTailnetPolicyPreview,
      onSaveRawSettings: _saveRawSettingsJSON,
      onSaveWorkspaceSettings: _saveWorkspaceSettings,
      onInsertGsdPrompt: _insertPrompt,
      onRunGsdPrompt: _submitPrompt,
      superpowerState: _projectSuperpower,
      superpowerConnected: _superpowerConnected,
      superpowerBusy: _superpowerBusy,
      superpowerTabAvailable: _superpowerTabAvailable,
      superpowerTabOpen: _superpowerTabOpen,
      onModeChanged: (mode) {
        setState(() {
          _reviewMode = mode;
          if (mode == ReviewPanelMode.todos) {
            _todosTabOpen = true;
          } else if (mode == ReviewPanelMode.review) {
            _reviewTabOpen = true;
          } else if (mode == ReviewPanelMode.settings) {
            _settingsTabOpen = true;
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = true;
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = true;
          }
        });
      },
      onReviewDiffScopeChanged: (scope) {
        setState(() {
          _reviewDiffScope = scope;
          _reviewTabOpen = true;
          _reviewMode = ReviewPanelMode.review;
          _rightPanelVisible = true;
        });
        if (scope == ReviewDiffScope.defaultBranch) {
          unawaited(_refreshDiff());
        }
      },
      onSelectMarkdown: (path) {
        setState(() {
          _selectedMarkdownArtifactPath = path;
          _reviewMode = ReviewPanelMode.markdown;
        });
      },
      onSelectBrowserTab: (id) {
        setState(() {
          _selectedBrowserTabId = id;
          _reviewMode = ReviewPanelMode.browser;
        });
      },
      onSelectPluginTab: _selectPluginSidebarTab,
      onCloseBrowserTab: (id) {
        setState(() {
          _browserTabs.removeWhere((tab) => tab.id == id);
          if (_selectedBrowserTabId == id) {
            _selectedBrowserTabId =
                _browserTabs.isEmpty ? '' : _browserTabs.last.id;
          }
          if (_reviewMode == ReviewPanelMode.browser &&
              _selectedBrowserTabId.isEmpty) {
            _selectFirstOpenRightPanelTab();
          }
        });
      },
      onClosePluginTab: _closePluginSidebarTab,
      onRestorePluginTab: _restorePluginSidebarTab,
      onOpenBrowserTabExternally: (tab) {
        unawaited(_openExternalBrowserTarget(tab.uri.toString()));
      },
      onSubmitBrowserElementPrompt: _submitBrowserElementPrompt,
      onCloseMode: (mode) {
        setState(() {
          if (mode == ReviewPanelMode.todos) {
            _todosTabOpen = false;
          } else if (mode == ReviewPanelMode.review) {
            _reviewTabOpen = false;
          } else if (mode == ReviewPanelMode.settings) {
            _settingsTabOpen = false;
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = false;
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = false;
          } else if (mode == ReviewPanelMode.plugin) {
            _openPluginTabIds.remove(_selectedPluginTabId);
          }
          if (_reviewMode == mode) {
            _selectFirstOpenRightPanelTab();
          }
        });
      },
      onRestoreMode: (mode) {
        setState(() {
          if (mode == ReviewPanelMode.todos) {
            _todosTabOpen = true;
          } else if (mode == ReviewPanelMode.review) {
            _reviewTabOpen = true;
          } else if (mode == ReviewPanelMode.settings) {
            _settingsTabOpen = true;
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = true;
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = true;
          } else if (mode == ReviewPanelMode.plugin &&
              _selectedPluginTabId.isNotEmpty) {
            _openPluginTabIds.add(_selectedPluginTabId);
          }
          _reviewMode = mode;
          _rightPanelVisible = true;
        });
      },
      onStartSuperpower: _startProjectSuperpower,
      onStartTransformerSuperpower: _startProjectTransformerSuperpower,
      onRequestSuperpowerMilestone: _requestProjectSuperpowerMilestone,
      onApproveSuperpower: _approveProjectSuperpower,
      onRefreshSuperpower: _loadProjectSuperpower,
      onRunPluginAction: _runPluginSidebarAction,
      onCloseMarkdown: (path) {
        setState(() {
          _markdownArtifactTabs.removeWhere((tab) => tab.reviewPath == path);
          if (_selectedMarkdownArtifactPath == path) {
            _selectedMarkdownArtifactPath = _markdownArtifactTabs.isEmpty
                ? ''
                : _markdownArtifactTabs.last.reviewPath;
          }
          if (_reviewMode == ReviewPanelMode.markdown &&
              _selectedMarkdownArtifactPath.isEmpty) {
            _selectFirstOpenRightPanelTab();
          }
        });
      },
      onRefresh: _refreshDiff,
      onReadMarkdownArtifact: (tab) {
        return _api.fetchFileContent(
          tab.absolutePath,
          cwd: _workspacePath,
        );
      },
    );
  }

  Widget _buildMobileProjectDrawer() {
    final width = MediaQuery.sizeOf(context).width;
    return SafeArea(
      bottom: false,
      child: SizedBox(
        width: math.min(width * 0.88, 360.0),
        child: _buildProjectSidebar(),
      ),
    );
  }

  Widget _buildMobileReviewDrawer() {
    final width = MediaQuery.sizeOf(context).width;
    return SafeArea(
      bottom: false,
      child: SizedBox(
        width: math.min(width * 0.94, 420.0),
        child: _buildReviewPanel(),
      ),
    );
  }

  Future<void> _openMobileTerminalSheet() async {
    if (_embeddedTerminals.isEmpty) {
      await _createTerminal();
    }
    if (!mounted) {
      return;
    }
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) {
        final size = MediaQuery.sizeOf(context);
        return SafeArea(
          top: false,
          child: SizedBox(
            height: size.height * 0.72,
            child: _TerminalPanel(
              terminals: _embeddedTerminals,
              activeTerminalId: _activeEmbeddedTerminal?.id,
              onSelectTerminal: (id) {
                setState(() {
                  _activeEmbeddedTerminalId = id;
                });
              },
              onCreateTerminal: _createTerminal,
              onCloseTerminal: _closeTerminal,
              onClear: _clearActiveTerminalHistory,
              onResizeHeight: (_) {},
              readOnly: true,
            ),
          ),
        );
      },
    );
  }

  Future<void> _openMobileDeveloperLogsSheet() async {
    await _refreshDeveloperLogs();
    if (!mounted) {
      return;
    }
    Timer? mobileLogsTimer;
    try {
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        backgroundColor: Colors.transparent,
        builder: (context) {
          return StatefulBuilder(
            builder: (context, setSheetState) {
              mobileLogsTimer ??=
                  Timer.periodic(const Duration(seconds: 2), (_) async {
                if (!mounted || !context.mounted) {
                  return;
                }
                await _refreshDeveloperLogs(quiet: true);
                if (context.mounted) {
                  setSheetState(() {});
                }
              });
              final size = MediaQuery.sizeOf(context);
              return SafeArea(
                top: false,
                child: SizedBox(
                  height: size.height * 0.72,
                  child: _DeveloperLogsPanel(
                    logs: _developerLogs,
                    sources: _developerLogSources,
                    scope: _developerLogScope,
                    error: _developerLogsError,
                    loading: _developerLogsLoading,
                    onRefresh: () async {
                      await _refreshDeveloperLogs();
                      if (context.mounted) {
                        setSheetState(() {});
                      }
                    },
                    onClose: () => Navigator.of(context).maybePop(),
                  ),
                ),
              );
            },
          );
        },
      );
    } finally {
      mobileLogsTimer?.cancel();
    }
  }

  Widget _buildComposer({
    EdgeInsetsGeometry padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    bool mobileLayout = false,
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
      dropActive: !mobileLayout && _attachmentDropActive,
      mobileLayout: mobileLayout,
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
      color: _conversationBackground,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final minHeight =
              constraints.maxHeight > 56 ? constraints.maxHeight - 56 : 0.0;
          return SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(
              _isMobileLayout(context) ? 14 : 24,
              _isMobileLayout(context) ? 18 : 28,
              _isMobileLayout(context) ? 14 : 24,
              math.max(MediaQuery.paddingOf(context).bottom,
                      _isMobileLayout(context) ? 14 : 28) +
                  8,
            ),
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: minHeight),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 850),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      _NewChatWelcomeBanner(projectName: _projectName),
                      const SizedBox(height: 24),
                      _buildComposer(
                        padding: EdgeInsets.zero,
                        mobileLayout: _isMobileLayout(context),
                      ),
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
    final hydrationError = _chatHydrationErrors[_activeChatId];
    if (hydrationError != null) {
      return Container(
        color: _conversationBackground,
        child: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'Couldn’t load conversation details.',
                  style: TextStyle(color: _text),
                ),
                const SizedBox(height: 8),
                Text(
                  hydrationError,
                  style: const TextStyle(color: _muted, fontSize: 12),
                  textAlign: TextAlign.center,
                ),
              ],
            ),
          ),
        ),
      );
    }
    if (_hydratingChatIds.contains(_activeChatId) && _messages.isEmpty) {
      return Container(
        color: _conversationBackground,
        child: const Center(
          child: Text(
            'Loading conversation details…',
            style: TextStyle(color: _muted),
          ),
        ),
      );
    }
    if (_messages.isEmpty) {
      return Container(
        color: _conversationBackground,
        child: const Center(
          child: Text(
            'Start a TasteCode turn or run a slash command.',
            style: TextStyle(color: _muted),
          ),
        ),
      );
    }
    return Container(
      color: _conversationBackground,
      child: ListView.builder(
        controller: _scrollController,
        padding: EdgeInsets.fromLTRB(
          _isMobileLayout(context) ? 14 : 24,
          _isMobileLayout(context) ? 16 : 26,
          _isMobileLayout(context) ? 14 : 24,
          _isMobileLayout(context) ? 12 : 18,
        ),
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
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _MessageView(
                      message: message,
                      onAnswerAsk: _answerAsk,
                      onStopTurn: _stopActiveChatTurn,
                      workspacePath: _workspacePath,
                      runtimeBaseUrl: _api.baseUrl,
                      onShowArtifactInReview: (path) =>
                          _handleRightPanelCommand(
                        RightPanelCommand.openArtifact(path: path),
                      ),
                      onOpenBrowserTarget: (target) => _handleRightPanelCommand(
                        isHttpUrl(target)
                            ? RightPanelCommand.openUrl(url: target)
                            : RightPanelCommand.openArtifact(
                                path: target,
                                preferredSurface: 'browser',
                              ),
                      ),
                      onOpenArtifact: _openArtifact,
                      turnChangeControls:
                          _turnChangeControlsForMessage(message),
                      isLatestAssistant:
                          message.role == MessageRole.assistant &&
                              index == _messages.length - 1,
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  _BrowserPanelTab? _showBrowserInRightPanel(String target) {
    if (!isBrowserPreviewableTarget(target)) {
      return null;
    }
    final tab = _BrowserPanelTab.fromTarget(target, _workspacePath);
    setState(() {
      final updatedTabs = upsertBrowserPanelTab(_browserTabs, tab);
      _browserTabs
        ..clear()
        ..addAll(updatedTabs);
      _selectedBrowserTabId = tab.id;
      _rightPanelVisible = true;
      _reviewMode = ReviewPanelMode.browser;
    });
    _openMobileRightPanelIfNeeded();
    return tab;
  }

  Future<void> _openExternalBrowserTarget(String target) async {
    try {
      await openExternalBrowser(target);
      if (!mounted) {
        return;
      }
      showTasteCodeToast(context, 'Opened in external browser');
    } catch (error) {
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        'Open browser failed: $error',
        error: true,
      );
    }
  }

  String _showArtifactInReview(String path) {
    final reviewPath = artifactReviewPath(path, _workspacePath);
    if (reviewPath.trim().isEmpty) {
      return '';
    }
    if (isBrowserPreviewablePath(reviewPath)) {
      return _showBrowserInRightPanel(reviewPath) == null ? '' : 'browser';
    }
    if (_isMarkdownArtifactPath(reviewPath)) {
      final absolutePath = artifactAbsolutePath(reviewPath, _workspacePath);
      if (absolutePath.trim().isEmpty) {
        return '';
      }
      setState(() {
        final tab = _MarkdownArtifactTab.fromPath(
          reviewPath: reviewPath,
          absolutePath: absolutePath,
        );
        _markdownArtifactTabs
          ..removeWhere((item) => item.reviewPath == reviewPath)
          ..add(tab);
        _selectedMarkdownArtifactPath = reviewPath;
        _rightPanelVisible = true;
        _reviewMode = ReviewPanelMode.markdown;
      });
      _openMobileRightPanelIfNeeded();
      return 'markdown';
    }
    setState(() {
      _selectedArtifactPath = reviewPath;
      _reviewDiffScope = reviewScopeForSelectedArtifact(
        currentScope: _reviewDiffScope,
        selectedPath: reviewPath,
        latestTurnSummary: _latestTurnChangeSummary,
      );
      _rightPanelVisible = true;
      _reviewTabOpen = true;
      _reviewMode = ReviewPanelMode.review;
    });
    _openMobileRightPanelIfNeeded();
    return 'review';
  }

  Future<void> _openArtifact(
    String path,
    ArtifactOpenAction action,
  ) async {
    final absolutePath = artifactAbsolutePath(path, _workspacePath);
    if (absolutePath.trim().isEmpty) {
      return;
    }
    if (action == ArtifactOpenAction.browserTab) {
      await _executeRightPanelCommand(
        RightPanelCommand.openArtifact(
          path: path,
          source: RightPanelCommandSource.userPanel,
          preferredSurface: 'browser',
        ),
      );
      return;
    }
    if (action == ArtifactOpenAction.externalBrowser) {
      await _openExternalBrowserTarget(Uri.file(absolutePath).toString());
      return;
    }
    if (action == ArtifactOpenAction.copyPath) {
      await Clipboard.setData(ClipboardData(text: absolutePath));
      if (mounted) {
        showTasteCodeToast(context, 'Artifact path copied');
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
        showTasteCodeToast(context, result);
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        'Open artifact failed: $error',
        error: true,
      );
    }
  }
}
