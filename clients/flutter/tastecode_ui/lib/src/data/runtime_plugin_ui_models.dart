// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class PluginUIManifestItem {
  const PluginUIManifestItem({
    required this.icon,
    required this.setup,
    required this.rightSidebarTabs,
  });

  factory PluginUIManifestItem.fromJson(Map<String, dynamic> json) {
    return PluginUIManifestItem(
      icon: _string(json['icon'], fallback: 'extension'),
      setup: PluginUISetupItem.fromJson(_jsonMap(json['setup'])),
      rightSidebarTabs: _list(json['rightSidebarTabs'])
          .map((item) => PluginRightSidebarTabItem.fromJson(_jsonMap(item)))
          .where((tab) => tab.id.isNotEmpty && tab.title.isNotEmpty)
          .toList(),
    );
  }

  static const empty = PluginUIManifestItem(
    icon: 'extension',
    setup: PluginUISetupItem.empty,
    rightSidebarTabs: [],
  );

  final String icon;
  final PluginUISetupItem setup;
  final List<PluginRightSidebarTabItem> rightSidebarTabs;
}

class PluginUISetupItem {
  const PluginUISetupItem({
    required this.title,
    required this.description,
    required this.requirements,
    required this.scopes,
    required this.primaryActionLabel,
    required this.primaryPrompt,
    required this.helpUrl,
  });

  factory PluginUISetupItem.fromJson(Map<String, dynamic> json) {
    return PluginUISetupItem(
      title: _string(json['title']),
      description: _string(json['description']),
      requirements: _stringList(json['requirements']),
      scopes: _stringList(json['scopes']),
      primaryActionLabel: _string(json['primaryActionLabel']),
      primaryPrompt: _string(json['primaryPrompt']),
      helpUrl: _string(json['helpUrl']),
    );
  }

  static const empty = PluginUISetupItem(
    title: '',
    description: '',
    requirements: <String>[],
    scopes: <String>[],
    primaryActionLabel: '',
    primaryPrompt: '',
    helpUrl: '',
  );

  final String title;
  final String description;
  final List<String> requirements;
  final List<String> scopes;
  final String primaryActionLabel;
  final String primaryPrompt;
  final String helpUrl;

  bool get isNotEmpty =>
      title.trim().isNotEmpty ||
      description.trim().isNotEmpty ||
      requirements.isNotEmpty ||
      scopes.isNotEmpty ||
      primaryPrompt.trim().isNotEmpty;
}

class PluginRightSidebarTabItem {
  const PluginRightSidebarTabItem({
    required this.id,
    required this.title,
    required this.icon,
    required this.description,
    required this.renderer,
    required this.tool,
    required this.inputLabel,
    required this.inputHint,
    required this.defaultOpen,
    required this.actions,
  });

  factory PluginRightSidebarTabItem.fromJson(Map<String, dynamic> json) {
    final title = _string(json['title'], fallback: _string(json['id']));
    return PluginRightSidebarTabItem(
      id: _string(json['id']),
      title: title,
      icon: _string(json['icon'], fallback: 'extension'),
      description: _string(json['description']),
      renderer: _string(json['renderer'], fallback: 'workflowPanel'),
      tool: _string(json['tool']),
      inputLabel: _string(json['inputLabel'], fallback: 'Request'),
      inputHint: _string(json['inputHint']),
      defaultOpen: _bool(json['defaultOpen']),
      actions: _list(json['actions'])
          .map((item) => PluginRightSidebarActionItem.fromJson(_jsonMap(item)))
          .where((action) => action.label.isNotEmpty)
          .toList(),
    );
  }

  final String id;
  final String title;
  final String icon;
  final String description;
  final String renderer;
  final String tool;
  final String inputLabel;
  final String inputHint;
  final bool defaultOpen;
  final List<PluginRightSidebarActionItem> actions;
}

const pluginActionExecutionAssistantWorkflow = 'assistant_workflow';
const pluginActionExecutionDirect = 'direct';

class PluginRightSidebarActionItem {
  const PluginRightSidebarActionItem({
    required this.id,
    required this.label,
    required this.description,
    required this.tool,
    required this.action,
    required this.promptTemplate,
    required this.execution,
    required this.primary,
  });

  factory PluginRightSidebarActionItem.fromJson(Map<String, dynamic> json) {
    final action = _string(json['action']);
    return PluginRightSidebarActionItem(
      id: _string(json['id'], fallback: action),
      label: _string(json['label']),
      description: _string(json['description']),
      tool: _string(json['tool']),
      action: action,
      promptTemplate: _string(json['promptTemplate']),
      execution: _string(json['execution']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String label;
  final String description;
  final String tool;
  final String action;
  final String promptTemplate;
  final String execution;
  final bool primary;

  bool get isAssistantWorkflow =>
      execution.trim() == pluginActionExecutionAssistantWorkflow;

  bool get isDirectExecution => execution.trim() == pluginActionExecutionDirect;
}

String pluginRightSidebarActionExecution(
  PluginRightSidebarTabItem tab,
  PluginRightSidebarActionItem action,
) {
  final execution = action.execution.trim();
  if (execution == pluginActionExecutionDirect ||
      execution == pluginActionExecutionAssistantWorkflow) {
    return execution;
  }
  if (tab.renderer.trim() == 'workflowPanel') {
    return pluginActionExecutionAssistantWorkflow;
  }
  return pluginActionExecutionDirect;
}

String pluginRightSidebarTabKey(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return '${plugin.id}:${tab.id}';
}

String pluginDisplayName(PluginSummaryItem plugin) {
  final pluginName =
      plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final normalizedName = pluginName.toLowerCase();
  final normalizedId = plugin.id.trim().toLowerCase();
  if (normalizedName == 'AutoByTaste' ||
      normalizedName == 'AutoByTaste' ||
      normalizedId == 'AutoByTaste' ||
      normalizedId.startsWith('AutoByTaste@')) {
    return 'AutoByTaste';
  }
  return pluginName;
}

String pluginSidebarActionDisplayText({
  required PluginSummaryItem plugin,
  required PluginRightSidebarActionItem action,
}) {
  final pluginName = pluginDisplayName(plugin);
  final actionLabel = action.label.trim();
  if (actionLabel.isEmpty) {
    return '$pluginName action';
  }
  return '$pluginName: $actionLabel';
}

String pluginSidebarDirectActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final trimmedInput = input.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final actionName = action.action.trim();
  final template = action.promptTemplate.trim();
  if (template.isNotEmpty) {
    return template
        .replaceAll('{plugin}', plugin.name)
        .replaceAll('{tool}', tool)
        .replaceAll('{action}', actionName)
        .replaceAll('{input}', trimmedInput);
  }
  final payload = <String, Object>{};
  if (actionName.isNotEmpty) {
    payload['action'] = actionName;
  }
  if (trimmedInput.isNotEmpty) {
    payload['args'] = trimmedInput;
    payload['objective'] = trimmedInput;
  }
  final encoded = jsonEncode(payload);
  return '/plugin run ${tool.isEmpty ? plugin.name : tool} $encoded';
}

String pluginSidebarActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  return pluginSidebarDirectActionPrompt(
    plugin: plugin,
    tab: tab,
    action: action,
    input: input,
  );
}

String pluginSidebarAssistantWorkflowPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final pluginName = pluginDisplayName(plugin);
  final actionLabel =
      action.label.trim().isEmpty ? action.action.trim() : action.label.trim();
  final actionName = action.action.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final trimmedInput = input.trim();
  final buffer = StringBuffer()
    ..writeln('Run the $pluginName right-panel workflow "$actionLabel".')
    ..writeln()
    ..writeln('Workflow metadata:')
    ..writeln('- Plugin: $pluginName')
    ..writeln('- Tool: ${tool.isEmpty ? plugin.id : tool}')
    ..writeln('- Action: ${actionName.isEmpty ? action.id : actionName}')
    ..writeln('- Source: right panel')
    ..writeln();
  if (trimmedInput.isNotEmpty) {
    buffer
      ..writeln('User-provided context:')
      ..writeln(trimmedInput)
      ..writeln();
  } else {
    buffer
      ..writeln('User-provided context: none')
      ..writeln();
  }
  final hasMcpServers = plugin.mcp.hasServers;
  buffer
    ..writeln('Instructions:')
    ..writeln(
      '1. Use the $pluginName plugin tool with action `${actionName.isEmpty ? action.id : actionName}` when the workflow needs plugin execution.',
    );
  if (hasMcpServers) {
    buffer
      ..writeln(
        '2. Use the configured MCP server when the workflow needs live external state.',
      )
      ..writeln(
        '3. Discover available MCP tools before attempting live $pluginName operations.',
      )
      ..writeln(
        '4. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '5. Do not post comments, apply labels, merge, close, create releases, or perform other destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '6. If the $pluginName plugin or MCP server is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '7. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  } else {
    buffer
      ..writeln(
        '2. Use the configured MCP server when the workflow needs live external state.',
      )
      ..writeln(
        '3. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '4. Do not post comments, apply labels, merge, close, create releases, or perform other destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '5. If the $pluginName plugin is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '6. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  }
  return buffer.toString().trimRight();
}
