// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _McpMarketplaceInstallDialog extends StatefulWidget {
  const _McpMarketplaceInstallDialog({required this.template});

  final McpMarketplaceTemplate template;

  @override
  State<_McpMarketplaceInstallDialog> createState() =>
      _McpMarketplaceInstallDialogState();
}

class _McpMarketplaceInstallDialogState
    extends State<_McpMarketplaceInstallDialog> {
  late final List<McpMarketplaceParameter> _parameters;
  final Map<String, TextEditingController> _valueControllers = {};
  final Map<String, TextEditingController> _secretEnvControllers = {};
  bool _enabled = false;

  @override
  void initState() {
    super.initState();
    _parameters = _mcpMarketplaceTemplateParameters(widget.template);
    for (final parameter in _parameters) {
      if (parameter.secret) {
        _secretEnvControllers[parameter.name] = TextEditingController(
          text: parameter.defaultEnv.trim().isEmpty
              ? _defaultMcpSecretEnv(parameter.name)
              : parameter.defaultEnv.trim(),
        );
      } else {
        _valueControllers[parameter.name] = TextEditingController()
          ..addListener(() => setState(() {}));
      }
    }
  }

  @override
  void dispose() {
    for (final controller in _valueControllers.values) {
      controller.dispose();
    }
    for (final controller in _secretEnvControllers.values) {
      controller.dispose();
    }
    super.dispose();
  }

  bool get _canInstall {
    for (final parameter in _parameters) {
      if (parameter.secret) {
        continue;
      }
      if ((_valueControllers[parameter.name]?.text.trim() ?? '').isEmpty) {
        return false;
      }
    }
    return true;
  }

  void _submit() {
    if (!_canInstall) {
      return;
    }
    final values = <String, String>{};
    final secretEnv = <String, String>{};
    for (final entry in _valueControllers.entries) {
      values[entry.key] = entry.value.text.trim();
    }
    for (final entry in _secretEnvControllers.entries) {
      secretEnv[entry.key] = entry.value.text.trim();
    }
    Navigator.of(context).pop(
      McpProviderInstallTemplateRequest(
        template: widget.template,
        values: values,
        secretEnv: secretEnv,
        enabled: _enabled,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final name = _mcpTemplateDisplayName(widget.template);
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('Install $name',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (widget.template.description.trim().isNotEmpty)
                Text(
                  widget.template.description.trim(),
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    height: 1.35,
                  ),
                ),
              if (_parameters.isNotEmpty) ...[
                const SizedBox(height: 14),
                for (final parameter in _parameters) ...[
                  _PluginGuideTextField(
                    controller: parameter.secret
                        ? _secretEnvControllers[parameter.name]!
                        : _valueControllers[parameter.name]!,
                    label: parameter.secret
                        ? '${parameter.name} environment variable'
                        : parameter.name,
                    hint: parameter.secret
                        ? _defaultMcpSecretEnv(parameter.name)
                        : parameter.description.trim().isEmpty
                            ? 'Value'
                            : parameter.description.trim(),
                  ),
                  const SizedBox(height: 10),
                ],
              ],
              CheckboxListTile(
                value: _enabled,
                onChanged: (value) => setState(() => _enabled = value ?? false),
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                title: Text(
                  'Enable after install',
                  style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                ),
                subtitle: Text(
                  'Leave off when credentials or local dependencies still need setup.',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _canInstall ? _submit : null,
          child: const Text('Install provider'),
        ),
      ],
    );
  }
}

final RegExp _mcpMarketplacePlaceholderPattern = RegExp(
  r'\{\{\s*([A-Za-z0-9_.-]+)(?:@([A-Za-z0-9_.-]+))?(?:::(.*?))?\s*\}\}',
);

String _mcpTemplateDisplayName(McpMarketplaceTemplate template) {
  if (template.name.trim().isNotEmpty) {
    return template.name.trim();
  }
  if (template.key.trim().isNotEmpty) {
    return template.key.trim();
  }
  if (template.url.trim().isNotEmpty) {
    return template.url.trim();
  }
  if (template.command.trim().isNotEmpty) {
    return template.command.trim();
  }
  return 'MCP provider';
}

List<McpMarketplaceParameter> _mcpMarketplaceTemplateParameters(
  McpMarketplaceTemplate template,
) {
  final parameters = <String, McpMarketplaceParameter>{};
  void collect(String value) {
    for (final match in _mcpMarketplacePlaceholderPattern.allMatches(value)) {
      final name = match.group(1)?.trim() ?? '';
      if (name.isEmpty) {
        continue;
      }
      final type = (match.group(2)?.trim().isEmpty ?? true)
          ? 'string'
          : match.group(2)!.trim().toLowerCase();
      final description = match.group(3)?.trim() ?? '';
      final secret = _mcpMarketplaceParameterSecret(type);
      final parameter = McpMarketplaceParameter(
        name: name,
        type: type,
        description: description,
        secret: secret,
        defaultEnv: secret ? _defaultMcpSecretEnv(name) : '',
      );
      final existing = parameters[name];
      if (existing == null) {
        parameters[name] = parameter;
      } else if (!existing.secret && parameter.secret) {
        parameters[name] = parameter;
      } else if (existing.description.trim().isEmpty &&
          description.isNotEmpty) {
        parameters[name] = McpMarketplaceParameter(
          name: existing.name,
          type: existing.type,
          description: description,
          secret: existing.secret,
          defaultEnv: existing.defaultEnv,
        );
      }
    }
  }

  collect(template.key);
  collect(template.name);
  collect(template.description);
  collect(template.transport);
  collect(template.command);
  collect(template.url);
  collect(template.homepage);
  collect(template.sourceUrl);
  for (final arg in template.args) {
    collect(arg);
  }
  for (final entry in template.env.entries) {
    collect(entry.key);
    collect(entry.value);
  }
  for (final entry in template.headers.entries) {
    collect(entry.key);
    collect(entry.value);
  }
  final values = parameters.values.toList()
    ..sort((a, b) => a.name.compareTo(b.name));
  return values;
}

bool _mcpMarketplaceParameterSecret(String type) {
  switch (type.trim().toLowerCase()) {
    case 'secret':
    case 'token':
    case 'password':
    case 'api_key':
    case 'apikey':
    case 'bearer':
      return true;
    default:
      return false;
  }
}

String _defaultMcpSecretEnv(String name) {
  final buffer = StringBuffer();
  var lastUnderscore = false;
  for (final codeUnit in name.trim().toUpperCase().codeUnits) {
    final valid = (codeUnit >= 65 && codeUnit <= 90) ||
        (codeUnit >= 48 && codeUnit <= 57);
    if (valid) {
      buffer.writeCharCode(codeUnit);
      lastUnderscore = false;
    } else if (!lastUnderscore) {
      buffer.write('_');
      lastUnderscore = true;
    }
  }
  final value = buffer.toString().replaceAll(RegExp(r'^_+|_+$'), '');
  return value.isEmpty ? 'MCP_SECRET' : value;
}
