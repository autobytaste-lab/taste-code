// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _McpCustomRemoteDialog extends StatefulWidget {
  const _McpCustomRemoteDialog();

  @override
  State<_McpCustomRemoteDialog> createState() => _McpCustomRemoteDialogState();
}

class _McpCustomRemoteDialogState extends State<_McpCustomRemoteDialog> {
  final _serverKeyController = TextEditingController();
  final _displayNameController = TextEditingController();
  final _descriptionController = TextEditingController();
  final _urlController = TextEditingController();
  final _headersController = TextEditingController();
  final _bearerTokenController = TextEditingController();
  String _transport = 'http';
  String _approvalPolicy = '';
  bool _enabled = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _serverKeyController.addListener(_handleChanged);
    _urlController.addListener(_handleChanged);
  }

  @override
  void dispose() {
    _serverKeyController
      ..removeListener(_handleChanged)
      ..dispose();
    _displayNameController.dispose();
    _descriptionController.dispose();
    _urlController
      ..removeListener(_handleChanged)
      ..dispose();
    _headersController.dispose();
    _bearerTokenController.dispose();
    super.dispose();
  }

  void _handleChanged() => setState(() => _error = null);

  bool get _canSubmit =>
      _serverKeyController.text.trim().isNotEmpty &&
      _urlController.text.trim().isNotEmpty;

  void _submit() {
    final serverKey = _serverKeyController.text.trim();
    final url = _urlController.text.trim();
    if (serverKey.isEmpty || url.isEmpty) {
      setState(() => _error = 'Server key and URL are required.');
      return;
    }
    final headers = _parseCustomMcpHeaders(_headersController.text);
    if (headers == null) {
      setState(
        () => _error =
            'Headers must use one “Name: value” or “Name=value” pair per line.',
      );
      return;
    }
    Navigator.of(context).pop(
      McpProviderInstallCustomRequest(
        serverKey: serverKey,
        displayName: _displayNameController.text.trim(),
        description: _descriptionController.text.trim(),
        url: url,
        transport: _transport,
        headers: headers,
        bearerToken: _bearerTokenController.text.trim(),
        enabled: _enabled,
        approvalPolicy: _approvalPolicy,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('Add custom remote MCP',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'Register a remote MCP server by URL. TasteCode stores the '
                'provider in your local settings and can enable it immediately.',
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 12, height: 1.35),
              ),
              const SizedBox(height: 14),
              _PluginGuideTextField(
                controller: _serverKeyController,
                label: 'Server key',
                hint: 'linear, my-docs, internal-tools',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _displayNameController,
                label: 'Display name',
                hint: 'Internal tools MCP',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _descriptionController,
                label: 'Description',
                hint: 'Optional short description',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _urlController,
                label: 'Remote MCP URL',
                hint: 'https://example.com/mcp',
              ),
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _transport,
                      dropdownColor: context.tcPalette.surface,
                      decoration:
                          _customMcpInputDecoration(context, 'Transport'),
                      style: TextStyle(
                          color: context.tcPalette.text, fontSize: 13),
                      items: const [
                        DropdownMenuItem(value: 'http', child: Text('HTTP')),
                        DropdownMenuItem(value: 'sse', child: Text('SSE')),
                      ],
                      onChanged: (value) => setState(
                        () => _transport = (value ?? 'http').trim(),
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _approvalPolicy,
                      dropdownColor: context.tcPalette.surface,
                      decoration:
                          _customMcpInputDecoration(context, 'Approval policy'),
                      style: TextStyle(
                          color: context.tcPalette.text, fontSize: 13),
                      items: const [
                        DropdownMenuItem(value: '', child: Text('Default')),
                        DropdownMenuItem(value: 'never', child: Text('Never')),
                        DropdownMenuItem(
                          value: 'on-request',
                          child: Text('On request'),
                        ),
                        DropdownMenuItem(
                          value: 'on-failure',
                          child: Text('On failure'),
                        ),
                        DropdownMenuItem(
                          value: 'untrusted',
                          child: Text('Untrusted'),
                        ),
                      ],
                      onChanged: (value) => setState(
                        () => _approvalPolicy = (value ?? '').trim(),
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _bearerTokenController,
                label: 'Bearer token',
                hint: 'Optional token stored with this provider',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _headersController,
                label: 'Headers',
                hint: 'X-API-Key: value\nX-Team=engineering',
              ),
              const SizedBox(height: 8),
              Text(
                'Custom headers are optional. Add one header per line using '
                '“Name: value” or “Name=value”.',
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 11, height: 1.3),
              ),
              CheckboxListTile(
                value: _enabled,
                onChanged: (value) => setState(() => _enabled = value ?? true),
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                title: Text(
                  'Enable after adding',
                  style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                ),
                subtitle: Text(
                  'Turn off if credentials or server access still need setup.',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ),
              if (_error != null) ...[
                const SizedBox(height: 8),
                Text(
                  _error!,
                  style: const TextStyle(color: tcRed, fontSize: 12),
                ),
              ],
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
          onPressed: _canSubmit ? _submit : null,
          child: const Text('Add provider'),
        ),
      ],
    );
  }
}

Map<String, String>? _parseCustomMcpHeaders(String value) {
  final headers = <String, String>{};
  for (final rawLine in value.split('\n')) {
    final line = rawLine.trim();
    if (line.isEmpty) {
      continue;
    }
    final colon = line.indexOf(':');
    final equals = line.indexOf('=');
    int separator;
    if (colon < 0) {
      separator = equals;
    } else if (equals < 0) {
      separator = colon;
    } else {
      separator = colon < equals ? colon : equals;
    }
    if (separator <= 0 || separator >= line.length - 1) {
      return null;
    }
    final key = line.substring(0, separator).trim();
    final headerValue = line.substring(separator + 1).trim();
    if (key.isEmpty || headerValue.isEmpty) {
      return null;
    }
    headers[key] = headerValue;
  }
  return headers;
}

InputDecoration _customMcpInputDecoration(BuildContext context, String label) {
  return InputDecoration(
    labelText: label,
    labelStyle: TextStyle(color: context.tcPalette.muted, fontSize: 12),
    isDense: true,
    filled: true,
    fillColor: context.tcPalette.sidebarBackground,
    border: OutlineInputBorder(
      borderRadius: BorderRadius.circular(8),
      borderSide: BorderSide(color: context.tcPalette.line),
    ),
    enabledBorder: OutlineInputBorder(
      borderRadius: BorderRadius.circular(8),
      borderSide: BorderSide(color: context.tcPalette.line),
    ),
    focusedBorder: OutlineInputBorder(
      borderRadius: BorderRadius.circular(8),
      borderSide: BorderSide(color: context.tcPalette.text),
    ),
  );
}
