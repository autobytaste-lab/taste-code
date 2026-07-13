// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class McpMarketplaceTemplate {
  const McpMarketplaceTemplate({
    required this.key,
    required this.name,
    required this.description,
    required this.transport,
    required this.command,
    this.args = const [],
    this.env = const {},
    required this.url,
    this.headers = const {},
    required this.homepage,
    required this.sourceUrl,
    this.displayCapabilities = const <PluginDisplayCapability>[],
  });

  factory McpMarketplaceTemplate.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceTemplate(
        key: _string(json['key']),
        name: _string(json['name']),
        description: _string(json['description']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        env: _stringMap(json['env']),
        url: _string(json['url']),
        headers: _stringMap(json['headers']),
        homepage: _string(json['homepage']),
        sourceUrl: _string(json['sourceUrl']),
        displayCapabilities: _list(json['tools'])
            .map((item) => PluginDisplayCapability.fromJson({
                  ..._jsonMap(item),
                  'pluginId': _string(
                    json['id'] ??
                        json['pluginId'] ??
                        json['plugin_id'] ??
                        json['key'],
                  ),
                  'serverName': _string(
                    json['serverName'] ??
                        json['server_name'] ??
                        json['mcpServer'] ??
                        json['key'],
                  ),
                }))
            .whereType<PluginDisplayCapability>()
            .toList(growable: false),
      );

  Map<String, Object?> toJson() => {
        if (key.trim().isNotEmpty) 'key': key.trim(),
        if (name.trim().isNotEmpty) 'name': name.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (command.trim().isNotEmpty) 'command': command.trim(),
        if (args.isNotEmpty) 'args': args,
        if (env.isNotEmpty) 'env': env,
        if (url.trim().isNotEmpty) 'url': url.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (homepage.trim().isNotEmpty) 'homepage': homepage.trim(),
        if (sourceUrl.trim().isNotEmpty) 'sourceUrl': sourceUrl.trim(),
      };

  final String key;
  final String name;
  final String description;
  final String transport;
  final String command;
  final List<String> args;
  final Map<String, String> env;
  final String url;
  final Map<String, String> headers;
  final String homepage;
  final String sourceUrl;
  final List<PluginDisplayCapability> displayCapabilities;
}

class McpMarketplaceCatalog {
  const McpMarketplaceCatalog({
    required this.templates,
    required this.sourceUrl,
    required this.fetchedAt,
    required this.cached,
  });

  factory McpMarketplaceCatalog.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceCatalog(
        templates: _list(json['templates'])
            .map((item) => McpMarketplaceTemplate.fromJson(_jsonMap(item)))
            .toList(),
        sourceUrl: _string(json['sourceUrl']),
        fetchedAt: _string(json['fetchedAt']),
        cached: _bool(json['cached']),
      );

  final List<McpMarketplaceTemplate> templates;
  final String sourceUrl;
  final String fetchedAt;
  final bool cached;
}

class McpMarketplaceParameter {
  const McpMarketplaceParameter({
    required this.name,
    required this.type,
    required this.description,
    required this.secret,
    required this.defaultEnv,
  });

  factory McpMarketplaceParameter.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceParameter(
        name: _string(json['name']),
        type: _string(json['type'], fallback: 'string'),
        description: _string(json['description']),
        secret: _bool(json['secret']),
        defaultEnv: _string(json['defaultEnv']),
      );

  final String name;
  final String type;
  final String description;
  final bool secret;
  final String defaultEnv;
}

class McpProviderInstallTemplateRequest {
  const McpProviderInstallTemplateRequest({
    required this.template,
    this.values = const {},
    this.secretEnv = const {},
    this.enabled,
    this.previewOnly = false,
  });

  Map<String, Object?> toJson() => {
        'template': template.toJson(),
        if (values.isNotEmpty) 'values': values,
        if (secretEnv.isNotEmpty) 'secretEnv': secretEnv,
        if (enabled != null) 'enabled': enabled,
        if (previewOnly) 'previewOnly': true,
      };

  final McpMarketplaceTemplate template;
  final Map<String, String> values;
  final Map<String, String> secretEnv;
  final bool? enabled;
  final bool previewOnly;
}

class McpProviderInstallTemplateResponse {
  const McpProviderInstallTemplateResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.configPreview,
    required this.parameters,
    required this.missing,
    required this.providers,
  });

  factory McpProviderInstallTemplateResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallTemplateResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
  final McpProvidersResponse providers;
}

class McpProviderInstallCustomRequest {
  const McpProviderInstallCustomRequest({
    required this.serverKey,
    required this.url,
    this.displayName = '',
    this.description = '',
    this.transport = 'http',
    this.headers = const {},
    this.headersHelper = '',
    this.bearerToken = '',
    this.enabled = true,
    this.approvalPolicy = '',
  });

  Map<String, Object?> toJson() => {
        'serverKey': serverKey.trim(),
        'url': url.trim(),
        if (displayName.trim().isNotEmpty) 'displayName': displayName.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (headersHelper.trim().isNotEmpty)
          'headersHelper': headersHelper.trim(),
        if (bearerToken.trim().isNotEmpty) 'bearerToken': bearerToken.trim(),
        'enabled': enabled,
        if (approvalPolicy.trim().isNotEmpty)
          'approvalPolicy': approvalPolicy.trim(),
      };

  final String serverKey;
  final String displayName;
  final String description;
  final String url;
  final String transport;
  final Map<String, String> headers;
  final String headersHelper;
  final String bearerToken;
  final bool enabled;
  final String approvalPolicy;
}

class McpProviderInstallCustomResponse {
  const McpProviderInstallCustomResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.providers,
    required this.installed,
    required this.activationStatus,
  });

  factory McpProviderInstallCustomResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallCustomResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
        installed: _bool(json['installed']),
        activationStatus: _string(json['activationStatus']),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final McpProvidersResponse providers;
  final bool installed;
  final String activationStatus;
}

class McpProviderInstallDeepLinkResponse {
  const McpProviderInstallDeepLinkResponse({
    required this.template,
    required this.configPreview,
    required this.parameters,
    required this.missing,
  });

  factory McpProviderInstallDeepLinkResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallDeepLinkResponse(
        template: McpMarketplaceTemplate.fromJson(_jsonMap(json['template'])),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
      );

  final McpMarketplaceTemplate template;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
}
