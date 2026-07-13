// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class McpProviderItem {
  const McpProviderItem({
    required this.id,
    required this.displayName,
    required this.description,
    required this.origin,
    required this.configScope,
    required this.pluginId,
    required this.pluginName,
    required this.declaredName,
    required this.runtimeName,
    required this.sourceUrl,
    required this.transport,
    required this.command,
    required this.args,
    required this.url,
    required this.active,
    required this.approvalPolicy,
    required this.status,
    required this.phase,
    required this.authType,
    required this.authRequired,
    required this.configKeys,
    required this.missingSecrets,
    required this.toolCount,
    required this.tools,
    required this.declaredToolNames,
    required this.promptCount,
    required this.prompts,
    required this.resourceCount,
    required this.resources,
    required this.lastError,
    required this.lastTestResult,
  });

  factory McpProviderItem.fromJson(Map<String, dynamic> json) =>
      McpProviderItem(
        id: _string(json['id']),
        displayName: _string(json['displayName']),
        description: _string(json['description']),
        origin: _string(json['origin']),
        configScope: _string(json['configScope']),
        pluginId: _string(json['pluginId']),
        pluginName: _string(json['pluginName']),
        declaredName: _string(json['declaredName']),
        runtimeName: _string(json['runtimeName']),
        sourceUrl: _string(json['sourceUrl']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        url: _string(json['url']),
        active: _bool(json['active']),
        approvalPolicy: _string(json['approvalPolicy'], fallback: 'never'),
        status: _string(json['status']),
        phase: _string(json['phase']),
        authType: _string(json['authType']),
        authRequired: _bool(json['authRequired']),
        configKeys: _stringList(json['configKeys']),
        missingSecrets: _list(json['missingSecrets'])
            .map((item) => McpProviderMissingSecret.fromJson(_jsonMap(item)))
            .toList(),
        toolCount: _int(json['toolCount']),
        tools: _list(json['tools'])
            .map((item) => McpProviderToolItem.fromJson(_jsonMap(item)))
            .toList(),
        declaredToolNames: _stringList(json['declaredToolNames']),
        promptCount: _int(json['promptCount']),
        prompts: _list(json['prompts'])
            .map((item) => McpProviderPromptItem.fromJson(_jsonMap(item)))
            .toList(),
        resourceCount: _int(json['resourceCount']),
        resources: _list(json['resources'])
            .map((item) => McpProviderResourceItem.fromJson(_jsonMap(item)))
            .toList(),
        lastError: _string(json['lastError']),
        lastTestResult: _string(json['lastTestResult']),
      );

  final String id;
  final String displayName;
  final String description;
  final String origin;
  final String configScope;
  final String pluginId;
  final String pluginName;
  final String declaredName;
  final String runtimeName;
  final String sourceUrl;
  final String transport;
  final String command;
  final List<String> args;
  final String url;
  final bool active;
  final String approvalPolicy;
  final String status;
  final String phase;
  final String authType;
  final bool authRequired;
  final List<String> configKeys;
  final List<McpProviderMissingSecret> missingSecrets;
  final int toolCount;
  final List<McpProviderToolItem> tools;
  final List<String> declaredToolNames;
  final int promptCount;
  final List<McpProviderPromptItem> prompts;
  final int resourceCount;
  final List<McpProviderResourceItem> resources;
  final String lastError;
  final String lastTestResult;

  bool get isPluginBacked =>
      pluginId.trim().isNotEmpty && declaredName.trim().isNotEmpty;
  bool get isReady => status == 'ready';
  bool get isDisabled => !active || status == 'disabled';
  bool get isBlocked => status == 'blocked_missing_secret';
  bool get needsSecrets => missingSecrets.isNotEmpty;
  bool get usesOAuth => authType.trim().toLowerCase() == 'oauth';

  List<String> get availableToolNames {
    final discovered = tools
        .map((tool) => tool.name)
        .where((name) => name.trim().isNotEmpty)
        .toList();
    return discovered.isNotEmpty ? discovered : declaredToolNames;
  }
}

class McpProviderMissingSecret {
  const McpProviderMissingSecret({
    required this.key,
    required this.prompt,
    required this.scope,
  });

  factory McpProviderMissingSecret.fromJson(Map<String, dynamic> json) =>
      McpProviderMissingSecret(
        key: _string(json['key']),
        prompt: _string(json['prompt']),
        scope: _string(json['scope'], fallback: 'user'),
      );

  final String key;
  final String prompt;
  final String scope;
}

class McpProviderToolItem {
  const McpProviderToolItem({
    required this.name,
    required this.description,
    required this.serverName,
  });

  factory McpProviderToolItem.fromJson(Map<String, dynamic> json) =>
      McpProviderToolItem(
        name: _string(json['name']),
        description: _string(json['description']),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final String serverName;
}

class McpProviderPromptItem {
  const McpProviderPromptItem({
    required this.name,
    required this.description,
    required this.arguments,
    required this.serverName,
  });

  factory McpProviderPromptItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptItem(
        name: _string(json['name']),
        description: _string(json['description']),
        arguments: _list(json['arguments'])
            .map((item) =>
                McpProviderPromptArgumentItem.fromJson(_jsonMap(item)))
            .toList(),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final List<McpProviderPromptArgumentItem> arguments;
  final String serverName;
}

class McpProviderPromptArgumentItem {
  const McpProviderPromptArgumentItem({
    required this.name,
    required this.description,
    required this.required,
  });

  factory McpProviderPromptArgumentItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptArgumentItem(
        name: _string(json['name']),
        description: _string(json['description']),
        required: _bool(json['required']),
      );

  final String name;
  final String description;
  final bool required;
}

class McpProviderResourceItem {
  const McpProviderResourceItem({
    required this.uri,
    required this.name,
    required this.description,
    required this.mimeType,
    required this.serverName,
  });

  factory McpProviderResourceItem.fromJson(Map<String, dynamic> json) =>
      McpProviderResourceItem(
        uri: _string(json['uri']),
        name: _string(json['name']),
        description: _string(json['description']),
        mimeType: _string(json['mimeType']),
        serverName: _string(json['serverName']),
      );

  final String uri;
  final String name;
  final String description;
  final String mimeType;
  final String serverName;
}

class McpProviderFailure {
  const McpProviderFailure({
    required this.pluginRoot,
    required this.kind,
    required this.source,
    required this.error,
  });

  factory McpProviderFailure.fromJson(Map<String, dynamic> json) =>
      McpProviderFailure(
        pluginRoot: _string(json['pluginRoot']),
        kind: _string(json['kind']),
        source: _string(json['source']),
        error: _string(json['error']),
      );

  final String pluginRoot;
  final String kind;
  final String source;
  final String error;
}
