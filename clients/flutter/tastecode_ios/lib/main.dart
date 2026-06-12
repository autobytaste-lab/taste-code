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
part 'src/components/conversation_layout.dart';
part 'src/components/conversation_header.dart';
part 'src/components/conversation_message.dart';
part 'src/components/conversation_workforce.dart';
part 'src/components/conversation_artifacts.dart';
part 'src/components/conversation_markdown.dart';
part 'src/components/conversation_activity.dart';
part 'src/components/conversation_tool_details.dart';
part 'src/components/conversation_ask.dart';
part 'src/components/sidebar.dart';
part 'src/components/sidebar_settings.dart';
part 'src/components/sidebar_projects.dart';
part 'src/components/sidebar_plugins.dart';
part 'src/components/sidebar_plugins_page.dart';
part 'src/components/sidebar_plugins_controls.dart';
part 'src/components/sidebar_plugins_detail.dart';
part 'src/components/sidebar_plugins_cards.dart';
part 'src/components/sidebar_plugins_helpers.dart';
part 'src/components/sidebar_history.dart';
part 'src/components/right_sidebar.dart';
part 'src/components/review_panel.dart';
part 'src/components/review_panel_shell.dart';
part 'src/components/review_panel_workspace.dart';
part 'src/components/review_panel_browser.dart';
part 'src/components/review_panel_artifacts.dart';
part 'src/components/review_panel_mermaid.dart';
part 'src/components/review_panel_diff.dart';
part 'src/components/terminal_panel.dart';
part 'src/components/composer.dart';
part 'src/components/composer_actions.dart';
part 'src/components/composer_gsd.dart';
part 'src/components/composer_welcome.dart';
part 'src/components/composer_core.dart';
part 'src/components/composer_input.dart';
part 'src/components/composer_footer.dart';
part 'src/components/composer_menus.dart';
part 'src/components/composer_attachments.dart';
part 'src/components/composer_popups.dart';
part 'src/components/server_control.dart';
part 'src/components/AutoByTaste_panel.dart';
part 'src/components/mobile_workspace.dart';
part 'src/domain/right_panel_protocol.dart';
part 'src/domain/browser_preview.dart';
part 'src/domain/presentation_helpers.dart';
part 'src/domain/presentation_helpers_todos.dart';
part 'src/domain/presentation_helpers_turns.dart';
part 'src/domain/presentation_helpers_tools.dart';
part 'src/domain/presentation_helpers_copy_logs.dart';
part 'src/domain/presentation_helpers_previews.dart';
part 'src/domain/presentation_helpers_artifacts.dart';
part 'src/domain/presentation_helpers_terminal.dart';
part 'src/domain/presentation_helpers_sidebar.dart';
part 'src/data/runtime_models.dart';
part 'src/data/runtime_models_chat.dart';
part 'src/data/mobile_chat_history_manager.dart';
part 'src/data/runtime_models_api.dart';
part 'src/data/runtime_models_settings.dart';
part 'src/data/runtime_models_plugins.dart';
part 'src/data/runtime_models_git.dart';
part 'src/data/runtime_models_runtime.dart';
part 'src/data/mobile_runtime_models.dart';
part 'src/data/ios_push_bridge.dart';
part 'src/data/ios_pairing_store.dart';
part 'src/core/error_reporting.dart';
part 'src/app/app_bootstrap.dart';
part 'src/app/ios_theme.dart';
part 'src/app/tastecode_ios_app.dart';
part 'src/app/tastecode_ios_home.dart';
part 'src/features/pairing/pairing_screen.dart';
part 'src/features/chat/chat_screen.dart';
part 'src/features/left_sidebar/mobile_left_sidebar.dart';
part 'src/features/right_panel/mobile_right_panel.dart';
part 'src/widgets/ios_panel.dart';
part 'src/widgets/ios_status_banner.dart';
part 'src/widgets/ios_info_tile.dart';
part 'src/legacy/desktop_shell.dart';

const _defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: '',
);
const _runtimeUrlPlaceholder = 'https://your-runtime.example.com';

String _initialPairingUrl(String value) {
  final trimmed = value.trim();
  return trimmed.isEmpty ? _runtimeUrlPlaceholder : trimmed;
}

const _blue = Color(0xff2563eb);
const _appBackground = Color(0xffffffff);
const _surface = Color(0xffffffff);
const _conversationBackground = Color(0xffffffff);
const _sidebarBackground = Color(0xfff9f9f9);
const _line = Color(0xffe5e7eb);
const _text = Color(0xff111827);
const _conversationText = Color(0xff111827);
const _appFontWeight = FontWeight.w400;
const _appStrongFontWeight = FontWeight.w500;
const _conversationFontWeight = _appFontWeight;
const _muted = Color(0xff6b7280);
const _toolRunningText = Color(0xff6b7280);
const _toolDoneText = Color(0xff6b7280);
const _softGrey = Color(0xfff4f4f5);
const _softBlue = Color(0xffeff6ff);
const _green = Color(0xff16a34a);
const _red = Color(0xffdc2626);
const _yellow = Color(0xffca8a04);
const _terminalBackground = Color(0xff0b0e14);
const _terminalText = Color(0xffd9e2f2);
const _terminalPaneBackground = Color(0xf2080b10);
const _terminalAccent = Color(0xff78e4c4);
const _assistantBodyFontSize = 14.0;
const _toolCallFontSize = _assistantBodyFontSize;
const _mobileToolCallFontSize = _assistantBodyFontSize;
const _mobileToolCallDetailFontSize = _assistantBodyFontSize;
const _iosTinyIconSize = 14.0;
const _iosSmallIconSize = 16.0;
const _iosActionIconSize = 18.0;
const _iosNavIconSize = 22.0;
const _iosComposerIconSize = 22.0;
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
  design,
  defaultMode,
  gsd,
  AutoByTaste,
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
    case TasteCodeUIMode.design:
      return 'Design';
    case TasteCodeUIMode.AutoByTaste:
      return 'AutoByTaste';
    case TasteCodeUIMode.gsd:
      return 'GSD';
    case TasteCodeUIMode.defaultMode:
      return 'Default';
  }
}

String tasteCodeUIModeTooltip(TasteCodeUIMode mode) {
  return 'Current mode: ${tasteCodeUIModeLabel(mode)}. Change workflow mode.';
}

IconData tasteCodeUIModeIcon(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.design:
      return Icons.design_services_outlined;
    case TasteCodeUIMode.AutoByTaste:
      return Icons.bolt_outlined;
    case TasteCodeUIMode.gsd:
      return Icons.route_outlined;
    case TasteCodeUIMode.defaultMode:
      return Icons.chat_bubble_outline;
  }
}

TasteCodeUIMode toggledTasteCodeUIMode(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.design:
      return TasteCodeUIMode.defaultMode;
    case TasteCodeUIMode.defaultMode:
      return TasteCodeUIMode.gsd;
    case TasteCodeUIMode.gsd:
      return TasteCodeUIMode.AutoByTaste;
    case TasteCodeUIMode.AutoByTaste:
      return TasteCodeUIMode.design;
  }
}

String AutoByTasteBootstrapPrompt([String context = '']) {
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/AutoByTaste bootstrap';
  }
  return '/AutoByTaste bootstrap "${gsdEscapeQuotedArgument(trimmed)}"';
}

String AutoByTasteRunPrompt(String skill, [String context = '']) {
  final normalizedSkill =
      skill.trim().isEmpty ? 'using-AutoByTaste' : skill.trim();
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/AutoByTaste run $normalizedSkill';
  }
  return '/AutoByTaste run $normalizedSkill "${gsdEscapeQuotedArgument(trimmed)}"';
}

bool isAutoByTastelashPrompt(String input) {
  final trimmed = input.trim().toLowerCase();
  return trimmed == '/AutoByTaste' ||
      trimmed.startsWith('/AutoByTaste ') ||
      trimmed == '/AutoByTaste' ||
      trimmed.startsWith('/AutoByTaste ');
}

bool shouldInjectAutoByTasteBrainstormingPrompt({
  required bool AutoByTasteMode,
  required bool chatAutoByTasteBootstrapped,
  required bool projectAutoByTasteActive,
  required String input,
  required bool hasAttachments,
}) {
  final trimmed = input.trim();
  return AutoByTasteMode &&
      !chatAutoByTasteBootstrapped &&
      !projectAutoByTasteActive &&
      !isAutoByTastelashPrompt(trimmed) &&
      (trimmed.isNotEmpty || hasAttachments);
}

String AutoByTasteModePromptForInput(
  String input, {
  required bool injectBrainstorming,
}) {
  final trimmed = input.trim();
  if (isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (injectBrainstorming) {
    return AutoByTasteRunPrompt('brainstorming', trimmed);
  }
  return trimmed;
}

String AutoByTasteModeDisplayText(
  String input, {
  required bool injectedBrainstorming,
}) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (!injectedBrainstorming) {
    return trimmed;
  }
  return 'AutoByTaste: "$trimmed"';
}

String AutoByTasteWorkflowPrompt(String action) {
  switch (action) {
    case 'brainstorm':
      return AutoByTasteRunPrompt(
        'brainstorming',
        'Refine this idea into an approved design before implementation.',
      );
    case 'plan':
      return AutoByTasteRunPrompt(
        'writing-plans',
        'Create a detailed implementation plan for the current approved design or requirements.',
      );
    case 'tdd':
      return AutoByTasteRunPrompt(
        'test-driven-development',
        'Implement the next feature or bugfix with a red-green-refactor cycle.',
      );
    case 'debug':
      return AutoByTasteRunPrompt(
        'systematic-debugging',
        'Investigate the issue from symptoms and find the root cause before proposing fixes.',
      );
    case 'review':
      return AutoByTasteRunPrompt(
        'requesting-code-review',
        'Review the current implementation against requirements and changed files.',
      );
    case 'finish':
      return AutoByTasteRunPrompt('finishing-a-development-branch');
    default:
      return AutoByTasteBootstrapPrompt();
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

Future<void> main() => bootstrapTasteCodeIosApp();
