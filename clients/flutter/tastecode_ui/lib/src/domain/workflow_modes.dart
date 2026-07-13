// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/material.dart';

import '../data/file_entry.dart';

enum TasteCodeUIMode {
  plan,
  design,
  defaultMode,
  gsd,
  AutoByTaste,
  featureManager,
  pluginMcp,
  mcpConnect,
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
    case TasteCodeUIMode.plan:
      return 'Plan';
    case TasteCodeUIMode.design:
      return 'Design';
    case TasteCodeUIMode.AutoByTaste:
      return 'AutoByTaste';
    case TasteCodeUIMode.featureManager:
      return 'Feature Manager';
    case TasteCodeUIMode.pluginMcp:
      return 'Plugin MCP';
    case TasteCodeUIMode.mcpConnect:
      return 'MCP Connect';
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
    case TasteCodeUIMode.plan:
      return Icons.manage_search_outlined;
    case TasteCodeUIMode.design:
      return Icons.design_services_outlined;
    case TasteCodeUIMode.AutoByTaste:
      return Icons.bolt_outlined;
    case TasteCodeUIMode.featureManager:
      return Icons.featured_play_list_outlined;
    case TasteCodeUIMode.pluginMcp:
      return Icons.extension_outlined;
    case TasteCodeUIMode.mcpConnect:
      return Icons.hub_outlined;
    case TasteCodeUIMode.gsd:
      return Icons.route_outlined;
    case TasteCodeUIMode.defaultMode:
      return Icons.chat_bubble_outline;
  }
}

TasteCodeUIMode toggledTasteCodeUIMode(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.plan:
      return TasteCodeUIMode.design;
    case TasteCodeUIMode.design:
      return TasteCodeUIMode.defaultMode;
    case TasteCodeUIMode.defaultMode:
      return TasteCodeUIMode.gsd;
    case TasteCodeUIMode.gsd:
      return TasteCodeUIMode.AutoByTaste;
    case TasteCodeUIMode.AutoByTaste:
      return TasteCodeUIMode.featureManager;
    case TasteCodeUIMode.featureManager:
      return TasteCodeUIMode.pluginMcp;
    case TasteCodeUIMode.pluginMcp:
      return TasteCodeUIMode.plan;
    case TasteCodeUIMode.mcpConnect:
      return TasteCodeUIMode.plan;
  }
}

const String pluginMcpBuilderSkillName = 'tastecode-plugin-mcp-builder';
const String featureManagerSkillName = 'tastecode-feature-manager';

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

String pluginMcpBuilderPrompt([String context = '']) {
  return AutoByTasteRunPrompt(pluginMcpBuilderSkillName, context);
}

String featureManagerPrompt([String context = '']) {
  return AutoByTasteRunPrompt(featureManagerSkillName, context);
}

bool isAutoByTastelashPrompt(String input) {
  final trimmed = input.trim().toLowerCase();
  return trimmed == '/autobytaste' || trimmed.startsWith('/autobytaste ');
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

bool shouldInjectPluginMcpBuilderPrompt({
  required bool pluginMcpMode,
  required String input,
  required bool hasAttachments,
}) {
  final trimmed = input.trim();
  return pluginMcpMode &&
      !isAutoByTastelashPrompt(trimmed) &&
      (trimmed.isNotEmpty || hasAttachments);
}

String pluginMcpModePromptForInput(
  String input, {
  required bool injectBuilder,
}) {
  final trimmed = input.trim();
  if (isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (injectBuilder) {
    return pluginMcpBuilderPrompt(trimmed);
  }
  return trimmed;
}

String pluginMcpModeDisplayText(
  String input, {
  required bool injectedBuilder,
}) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (!injectedBuilder) {
    return trimmed;
  }
  return 'plugin mcp: "$trimmed"';
}

bool shouldInjectFeatureManagerPrompt({
  required bool featureManagerMode,
  required String input,
  required bool hasAttachments,
}) {
  final trimmed = input.trim();
  return featureManagerMode &&
      !isAutoByTastelashPrompt(trimmed) &&
      (trimmed.isNotEmpty || hasAttachments);
}

String featureManagerModePromptForInput(
  String input, {
  required bool injectFeatureManager,
}) {
  final trimmed = input.trim();
  if (isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (injectFeatureManager) {
    return featureManagerPrompt(trimmed);
  }
  return trimmed;
}

String featureManagerModeDisplayText(
  String input, {
  required bool injectedFeatureManager,
}) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  if (!injectedFeatureManager) {
    return trimmed;
  }
  return 'feature manager: "$trimmed"';
}

bool isMcpSlashPrompt(String input) {
  final trimmed = input.trim().toLowerCase();
  return trimmed == '/mcp' || trimmed.startsWith('/mcp ');
}

String mcpConnectPrompt([String context = '']) {
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/mcp connect';
  }
  return '/mcp connect "${gsdEscapeQuotedArgument(trimmed)}"';
}

String mcpConnectTestPrompt(String clientIdOrServerKey) {
  final target = clientIdOrServerKey.trim();
  return '/mcp connect-test ${gsdEscapeQuotedArgument(target)}';
}

String mcpConnectModePromptForInput(String input) {
  final trimmed = input.trim();
  if (isMcpSlashPrompt(trimmed)) {
    return trimmed;
  }
  return mcpConnectPrompt(trimmed);
}

String mcpConnectModeDisplayText(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isMcpSlashPrompt(trimmed)) {
    return trimmed;
  }
  return 'mcp connect: "${gsdEscapeQuotedArgument(trimmed)}"';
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
