part of '../tastecode_ui.dart';

class _PluginMcpGuideDialog extends StatefulWidget {
  const _PluginMcpGuideDialog();

  @override
  State<_PluginMcpGuideDialog> createState() => _PluginMcpGuideDialogState();
}

class _PluginMcpGuideDialogState extends State<_PluginMcpGuideDialog> {
  final _sourceController = TextEditingController();
  final _serverController = TextEditingController();
  final _bundleController = TextEditingController(text: 'user-mcp');
  final _secretKeyController = TextEditingController();
  final _secretPromptController = TextEditingController();
  final _smokeNameController = TextEditingController(text: 'list tools');
  final _smokeToolController = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _sourceController.dispose();
    _serverController.dispose();
    _bundleController.dispose();
    _secretKeyController.dispose();
    _secretPromptController.dispose();
    _smokeNameController.dispose();
    _smokeToolController.dispose();
    super.dispose();
  }

  void _submit() {
    final source = _sourceController.text.trim();
    final serverName = _serverController.text.trim();
    final smokeTool = _smokeToolController.text.trim();
    if (source.isEmpty || serverName.isEmpty || smokeTool.isEmpty) {
      setState(() {
        _error = 'Source, server name, and smoke-test tool are required.';
      });
      return;
    }
    final secretKey = _secretKeyController.text.trim();
    final secrets = <String, String>{};
    if (secretKey.isNotEmpty) {
      secrets[secretKey] = _secretPromptController.text.trim().isEmpty
          ? secretKey
          : _secretPromptController.text.trim();
    }
    Navigator.of(context).pop(
      PluginMcpGuideRequest(
        source: source,
        serverName: serverName,
        bundleName: _bundleController.text.trim().isEmpty
            ? 'user-mcp'
            : _bundleController.text.trim(),
        requiredSecrets: secrets,
        smokeTests: [
          PluginMcpSmokeTestSpec(
            name: _smokeNameController.text.trim().isEmpty
                ? smokeTool
                : _smokeNameController.text.trim(),
            tool: smokeTool,
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('Add MCP server',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 520,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'Create a user plugin bundle from an install command, local project path, or repository URL. Secret values are never requested here.',
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 12, height: 1.35),
              ),
              const SizedBox(height: 12),
              _PluginGuideTextField(
                controller: _sourceController,
                label: 'Source',
                hint: 'npx -y @modelcontextprotocol/server-github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _serverController,
                label: 'Server name',
                hint: 'github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _bundleController,
                label: 'Plugin bundle',
                hint: 'user-mcp',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretKeyController,
                label: 'Required secret key (optional)',
                hint: 'GITHUB_TOKEN',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretPromptController,
                label: 'Secret prompt (optional)',
                hint: 'GitHub token',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeNameController,
                label: 'Smoke test name',
                hint: 'list tools',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeToolController,
                label: 'Smoke test tool',
                hint: 'search_repositories',
              ),
              if (_error != null) ...[
                const SizedBox(height: 10),
                Text(_error!,
                    style: const TextStyle(color: tcRed, fontSize: 12)),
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
          onPressed: _submit,
          child: const Text('Create MCP plugin'),
        ),
      ],
    );
  }
}

class _PluginGuideTextField extends StatelessWidget {
  const _PluginGuideTextField({
    required this.controller,
    required this.label,
    required this.hint,
    this.obscureText = false,
  });

  final TextEditingController controller;
  final String label;
  final String hint;
  final bool obscureText;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      obscureText: obscureText,
      style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: TextStyle(color: context.tcPalette.muted),
        hintText: hint,
        hintStyle: const TextStyle(color: Color(0xff777777)),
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
      ),
    );
  }
}

class _McpMarketplaceCatalogDialog extends StatefulWidget {
  const _McpMarketplaceCatalogDialog({required this.templates});

  final List<McpMarketplaceTemplate> templates;

  @override
  State<_McpMarketplaceCatalogDialog> createState() =>
      _McpMarketplaceCatalogDialogState();
}

class _McpMarketplaceCatalogDialogState
    extends State<_McpMarketplaceCatalogDialog> {
  final _searchController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _searchController.addListener(() => setState(() {}));
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  List<McpMarketplaceTemplate> _filteredTemplates() {
    final query = _searchController.text.trim().toLowerCase();
    final templates = widget.templates.where((template) {
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        template.key,
        template.name,
        template.description,
        template.command,
        template.url,
        template.homepage,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList();
    templates.sort((a, b) => _mcpTemplateDisplayName(a)
        .toLowerCase()
        .compareTo(_mcpTemplateDisplayName(b).toLowerCase()));
    return templates;
  }

  @override
  Widget build(BuildContext context) {
    final templates = _filteredTemplates();
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('MCP Marketplace',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 620,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _PluginGuideTextField(
              controller: _searchController,
              label: 'Search templates',
              hint: 'github, files, docs',
            ),
            const SizedBox(height: 12),
            ConstrainedBox(
              constraints: const BoxConstraints(maxHeight: 430),
              child: templates.isEmpty
                  ? Center(
                      child: Padding(
                        padding: const EdgeInsets.all(24),
                        child: Text(
                          'No marketplace templates found.',
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 13),
                        ),
                      ),
                    )
                  : ListView.separated(
                      shrinkWrap: true,
                      itemCount: templates.length,
                      separatorBuilder: (_, __) => const SizedBox(height: 8),
                      itemBuilder: (context, index) {
                        final template = templates[index];
                        return _McpMarketplaceTemplateTile(
                          template: template,
                          onInstall: () => Navigator.of(context).pop(template),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Close'),
        ),
      ],
    );
  }
}

class _McpMarketplaceTemplateTile extends StatelessWidget {
  const _McpMarketplaceTemplateTile({
    required this.template,
    required this.onInstall,
  });

  final McpMarketplaceTemplate template;
  final VoidCallback onInstall;

  @override
  Widget build(BuildContext context) {
    final transport = template.command.trim().isNotEmpty
        ? 'stdio'
        : template.transport.trim().isNotEmpty
            ? template.transport.trim()
            : 'http';
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.sidebarBackground,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.extension_outlined,
              color: context.tcPalette.muted, size: 18),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  _mcpTemplateDisplayName(template),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (template.description.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    template.description.trim(),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.3,
                    ),
                  ),
                ],
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _McpProviderPill(label: transport),
                    if (template.key.trim().isNotEmpty)
                      _McpProviderPill(label: template.key.trim()),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          _McpProviderHeaderButton(
            icon: Icons.add,
            label: 'Install',
            onTap: onInstall,
          ),
        ],
      ),
    );
  }
}

class _McpCustomRemoteDialog extends StatefulWidget {
  const _McpCustomRemoteDialog();

  @override
  State<_McpCustomRemoteDialog> createState() => _McpCustomRemoteDialogState();
}

class _TikTokMcpSetupInput {
  const _TikTokMcpSetupInput({
    required this.clientKey,
    required this.clientSecret,
    required this.redirectUri,
    required this.scopes,
    required this.tokenDir,
  });

  final String clientKey;
  final String clientSecret;
  final String redirectUri;
  final List<String> scopes;
  final String tokenDir;
}

class _TikTokMcpSetupDialog extends StatefulWidget {
  const _TikTokMcpSetupDialog({
    required this.initialRedirectUri,
  });

  final String initialRedirectUri;

  @override
  State<_TikTokMcpSetupDialog> createState() => _TikTokMcpSetupDialogState();
}

class _TikTokMcpSetupDialogState extends State<_TikTokMcpSetupDialog> {
  final _clientKeyController = TextEditingController();
  final _clientSecretController = TextEditingController();
  final _scopesController = TextEditingController(
    text: 'user.info.basic,user.info.profile,user.info.stats,video.list',
  );
  late final TextEditingController _redirectUriController;
  final _tokenDirController = TextEditingController();
  String _error = '';

  @override
  void initState() {
    super.initState();
    _redirectUriController = TextEditingController(
      text: widget.initialRedirectUri,
    );
  }

  @override
  void dispose() {
    _clientKeyController.dispose();
    _clientSecretController.dispose();
    _scopesController.dispose();
    _redirectUriController.dispose();
    _tokenDirController.dispose();
    super.dispose();
  }

  void _submit() {
    final clientKey = _clientKeyController.text.trim();
    final clientSecret = _clientSecretController.text.trim();
    final redirectUri = _redirectUriController.text.trim();
    final scopes = _parseTikTokScopes(_scopesController.text);
    if (clientKey.isEmpty || clientSecret.isEmpty || redirectUri.isEmpty) {
      setState(() {
        _error = 'Client key, client secret, and redirect URI are required.';
      });
      return;
    }
    if (scopes.isEmpty) {
      setState(() {
        _error = 'At least one OAuth scope is required.';
      });
      return;
    }
    final parsedRedirect = Uri.tryParse(redirectUri);
    if (parsedRedirect == null ||
        !parsedRedirect.hasScheme ||
        parsedRedirect.host.trim().isEmpty) {
      setState(() {
        _error = 'Redirect URI must be a complete http or https URL.';
      });
      return;
    }
    Navigator.of(context).pop(
      _TikTokMcpSetupInput(
        clientKey: clientKey,
        clientSecret: clientSecret,
        redirectUri: redirectUri,
        scopes: scopes,
        tokenDir: _tokenDirController.text.trim(),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text(
        'TikTok MCP setup',
        style: TextStyle(color: context.tcPalette.text),
      ),
      content: SizedBox(
        width: 520,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _PluginGuideTextField(
                controller: _clientKeyController,
                label: 'TikTok client key',
                hint: 'Client key from TikTok Developer app',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _clientSecretController,
                label: 'TikTok client secret',
                hint: 'Client secret',
                obscureText: true,
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _redirectUriController,
                label: 'Redirect URI',
                hint: widget.initialRedirectUri,
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _scopesController,
                label: 'OAuth scopes',
                hint: 'user.info.basic',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _tokenDirController,
                label: 'Token directory',
                hint: 'Optional; defaults to ~/.config/mcp-tiktok',
              ),
              if (_error.isNotEmpty) ...[
                const SizedBox(height: 10),
                Text(
                  _error,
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
          onPressed: _submit,
          child: const Text('Enable and login'),
        ),
      ],
    );
  }
}

class _TikTokMcpCallbackInput {
  const _TikTokMcpCallbackInput({
    required this.code,
    required this.state,
  });

  final String code;
  final String state;
}

class _TikTokMcpCallbackDialog extends StatefulWidget {
  const _TikTokMcpCallbackDialog({
    required this.opened,
    required this.authorizationUrl,
    required this.state,
  });

  final bool opened;
  final String authorizationUrl;
  final String state;

  @override
  State<_TikTokMcpCallbackDialog> createState() =>
      _TikTokMcpCallbackDialogState();
}

class _TikTokMcpCallbackDialogState extends State<_TikTokMcpCallbackDialog> {
  final _callbackController = TextEditingController();
  final _stateController = TextEditingController();
  String _error = '';

  @override
  void initState() {
    super.initState();
    _stateController.text = widget.state;
  }

  @override
  void dispose() {
    _callbackController.dispose();
    _stateController.dispose();
    super.dispose();
  }

  void _submit() {
    final parsed = _parseTikTokCallback(
      _callbackController.text.trim(),
      _stateController.text.trim(),
    );
    if (parsed == null) {
      setState(() {
        _error = 'Paste the redirect URL or authorization code from TikTok.';
      });
      return;
    }
    Navigator.of(context).pop(parsed);
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text(
        'Finish TikTok login',
        style: TextStyle(color: context.tcPalette.text),
      ),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (widget.authorizationUrl.trim().isNotEmpty) ...[
                SelectableText(
                  widget.authorizationUrl.trim(),
                  maxLines: 4,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 11,
                    height: 1.3,
                  ),
                ),
                const SizedBox(height: 12),
              ],
              _PluginGuideTextField(
                controller: _callbackController,
                label: 'Redirect URL or code',
                hint: 'https://.../callback?code=...&state=...',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _stateController,
                label: 'State',
                hint: widget.state,
              ),
              if (_error.isNotEmpty) ...[
                const SizedBox(height: 10),
                Text(
                  _error,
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
          onPressed: _submit,
          child: const Text('Complete login'),
        ),
      ],
    );
  }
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

class _PluginTabButton extends StatelessWidget {
  const _PluginTabButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final foreground = selected
        ? palette.rightPanelTabSelectedForeground
        : palette.rightPanelTabForeground;
    return Material(
      color: selected ? palette.rightPanelTabSelectedFill : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 32,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10),
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  color: foreground,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginTopButton extends StatelessWidget {
  const _PluginTopButton({
    required this.label,
    this.icon,
    this.onTap,
    this.busy = false,
  });

  final String label;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final enabled = onTap != null;
    final foreground = enabled ? palette.text : palette.muted;
    final child = Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: enabled ? palette.surface : palette.subtleFill,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: palette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (busy) ...[
            SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                color: palette.muted,
              ),
            ),
            const SizedBox(width: 8),
          ] else if (icon != null) ...[
            Icon(icon, size: 15, color: foreground),
            const SizedBox(width: 6),
          ],
          Text(
            label,
            style: TextStyle(
              color: foreground,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
    if (!enabled) {
      return child;
    }
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: child,
      ),
    );
  }
}

class _PluginFilterPill extends StatelessWidget {
  const _PluginFilterPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 34,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            label,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 4),
          Icon(Icons.keyboard_arrow_down,
              color: context.tcPalette.muted, size: 16),
        ],
      ),
    );
  }
}

class _PluginBackButton extends StatelessWidget {
  const _PluginBackButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 30,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.arrow_back,
                    color: context.tcPalette.muted, size: 15),
                const SizedBox(width: 6),
                Text(
                  'Plugins',
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginDetailHeader extends StatelessWidget {
  const _PluginDetailHeader({
    required this.plugin,
    required this.busy,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _PluginLogoMark(plugin: plugin, size: 46),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  plugin.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 16,
                    height: 1.15,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 5),
                Text(
                  _pluginSubtitle(plugin),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    height: 1.3,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 9),
                Wrap(
                  spacing: 7,
                  runSpacing: 7,
                  children: [
                    _PluginDetailPill(
                      label: plugin.enabled ? 'Enabled' : 'Available',
                      color: plugin.enabled ? tcGreen : tcMuted,
                    ),
                    if (plugin.kind.trim().isNotEmpty)
                      _PluginDetailPill(
                          label: plugin.kind, color: context.tcPalette.text),
                    _PluginDetailPill(
                      label: '${plugin.toolCount} tools',
                      color: context.tcPalette.muted,
                    ),
                    if (plugin.version.trim().isNotEmpty)
                      _PluginDetailPill(
                        label: 'v${plugin.version}',
                        color: context.tcPalette.muted,
                      ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          _PluginInstallControl(
            enabled: plugin.enabled,
            busy: busy,
            onTap: onToggle,
          ),
        ],
      ),
    );
  }
}

class _PluginDetailMain extends StatelessWidget {
  const _PluginDetailMain({
    required this.plugin,
    required this.busyId,
    required this.onConnectOAuth,
    required this.onOpenMcpProvider,
  });

  final PluginSummaryItem plugin;
  final String? busyId;
  final ValueChanged<PluginMcpServerStatus> onConnectOAuth;
  final ValueChanged<PluginMcpServerStatus> onOpenMcpProvider;

  @override
  Widget build(BuildContext context) {
    final features = _pluginFeatureItems(plugin);
    final includes = _pluginIncludeItems(plugin);
    final guide = _pluginGuideItems(plugin);
    final useCases = _pluginUseCaseItems(plugin);
    final mcpServers = plugin.mcp.servers;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (includes.isNotEmpty) ...[
          _PluginDetailSection(
            title: 'Includes',
            children: [
              for (final item in includes) _PluginIncludeRow(item: item),
            ],
          ),
          const SizedBox(height: 14),
        ],
        _PluginDetailSection(
          title: 'Features',
          children: [
            for (final item in features)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
        const SizedBox(height: 14),
        if (mcpServers.isNotEmpty) ...[
          _PluginDetailSection(
            title: 'MCP Client Servers',
            children: [
              for (var i = 0; i < mcpServers.length; i += 1) ...[
                _PluginMcpServerDetailCard(
                  server: mcpServers[i],
                  busy: busyId ==
                      'mcp-oauth:${plugin.id}:${mcpServers[i].declaredName}',
                  onConnectOAuth: () => onConnectOAuth(mcpServers[i]),
                  onOpenProvider: () => onOpenMcpProvider(mcpServers[i]),
                ),
                if (i != mcpServers.length - 1) const SizedBox(height: 10),
              ],
            ],
          ),
          const SizedBox(height: 14),
        ],
        _PluginDetailSection(
          title: 'User Guide',
          children: [
            for (var i = 0; i < guide.length; i += 1)
              _PluginDetailStep(number: i + 1, text: guide[i]),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Use Cases',
          children: [
            for (final item in useCases)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
      ],
    );
  }
}

class _PluginMcpServerDetailCard extends StatelessWidget {
  const _PluginMcpServerDetailCard({
    required this.server,
    required this.busy,
    required this.onConnectOAuth,
    required this.onOpenProvider,
  });

  final PluginMcpServerStatus server;
  final bool busy;
  final VoidCallback onConnectOAuth;
  final VoidCallback onOpenProvider;

  @override
  Widget build(BuildContext context) {
    final name = server.declaredName.trim().isEmpty
        ? server.runtimeName.trim()
        : server.declaredName.trim();
    final transport =
        server.transport.trim().isEmpty ? 'stdio' : server.transport.trim();
    final url = server.url.trim();
    final oauthLabel = _pluginMcpOAuthLabel(server);
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.panelSoft,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              Expanded(
                child: Text(
                  name.isEmpty ? 'MCP server' : name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              _PluginMcpOAuthButton(
                label: 'Provider',
                busy: false,
                enabled: true,
                onPressed: onOpenProvider,
              ),
              if (server.usesOAuth) ...[
                const SizedBox(width: 8),
                _PluginMcpOAuthButton(
                  label: _pluginMcpOAuthButtonLabel(server),
                  busy: busy,
                  enabled: server.canOAuthConnect && !busy,
                  onPressed: onConnectOAuth,
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _PluginDetailPill(
                  label: transport, color: context.tcPalette.muted),
              _PluginDetailPill(
                label: _pluginMcpAuthLabel(server),
                color: server.usesOAuth ? const Color(0xff9fc1ff) : tcMuted,
              ),
              if (oauthLabel.isNotEmpty)
                _PluginDetailPill(
                    label: oauthLabel, color: context.tcPalette.muted),
              _PluginDetailPill(
                label: _pluginMcpServerStateLabel(server),
                color: server.isReady ? const Color(0xff88c999) : tcMuted,
              ),
            ],
          ),
          if (url.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              url,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.3,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
          if (server.toolsets.isNotEmpty) ...[
            const SizedBox(height: 10),
            Text(
              'Toolsets (${server.toolsets.length})',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final toolset in server.toolsets)
                  Tooltip(
                    message: _pluginMcpToolsetTooltip(toolset),
                    child: _PluginDetailPill(
                      label: toolset.name,
                      color: _pluginMcpToolsetColor(toolset),
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _PluginMcpOAuthButton extends StatelessWidget {
  const _PluginMcpOAuthButton({
    required this.label,
    required this.busy,
    required this.enabled,
    required this.onPressed,
  });

  final String label;
  final bool busy;
  final bool enabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 30,
      child: TextButton.icon(
        onPressed: enabled ? onPressed : null,
        icon: busy
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.login, size: 15),
        label: Text(
          busy ? 'Connecting' : label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        style: TextButton.styleFrom(
          backgroundColor: context.tcPalette.softGrey,
          foregroundColor: context.tcPalette.text,
          disabledForegroundColor: context.tcPalette.muted,
          padding: const EdgeInsets.symmetric(horizontal: 10),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(8),
            side: BorderSide(color: context.tcPalette.line),
          ),
          textStyle: const TextStyle(
            fontSize: 12,
            height: 1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

String _pluginMcpToolsetTooltip(PluginMcpToolsetItem toolset) {
  final parts = <String>[];
  final name = toolset.name.trim();
  if (name.isNotEmpty) {
    parts.add(name);
  }
  final description = toolset.description.trim();
  if (description.isNotEmpty) {
    parts.add(description);
  }
  final availability = toolset.availability.trim();
  if (availability.isNotEmpty) {
    parts.add(availability.replaceAll('_', ' '));
  }
  return parts.join('\n');
}

Color _pluginMcpToolsetColor(PluginMcpToolsetItem toolset) {
  final availability = toolset.availability.trim().toLowerCase();
  if (toolset.special || toolset.isDefault) {
    return const Color(0xff9fc1ff);
  }
  if (availability == 'remote_only') {
    return const Color(0xffd6adff);
  }
  if (availability == 'local') {
    return const Color(0xff88c999);
  }
  return tcMuted;
}

String _pluginMcpAuthLabel(PluginMcpServerStatus server) {
  final authType = server.authType.trim().toLowerCase();
  if (authType == 'oauth') {
    return 'OAuth';
  }
  if (authType == 'headers') {
    return 'Headers';
  }
  if (authType == 'env') {
    return 'Env';
  }
  return server.authRequired ? 'Auth required' : 'No auth';
}

String _pluginMcpOAuthLabel(PluginMcpServerStatus server) {
  if (!server.usesOAuth) {
    return '';
  }
  final status = server.oauthStatus.trim().toLowerCase();
  if (status == 'authenticated') {
    return 'Authenticated';
  }
  if (status == 'auth_required') {
    return 'Needs auth';
  }
  if (status == 'not_configured' || !server.canOAuthConnect) {
    return 'Not configured';
  }
  if (status == 'error') {
    return 'Auth error';
  }
  if (status.isEmpty) {
    return 'Needs auth';
  }
  return status.replaceAll('_', ' ');
}

String _pluginMcpOAuthButtonLabel(PluginMcpServerStatus server) {
  if (!server.canOAuthConnect) {
    return 'Not configured';
  }
  return server.oauthStatus.trim().toLowerCase() == 'authenticated'
      ? 'Reconnect'
      : 'Connect';
}

String _pluginMcpServerStateLabel(PluginMcpServerStatus server) {
  if (server.isReady) {
    return 'Ready';
  }
  if (server.isBlocked) {
    return 'Blocked';
  }
  final state = server.state.trim();
  if (state.isEmpty) {
    return 'Declared';
  }
  return state.replaceAll('_', ' ');
}

bool _isTikTokMcpPlugin(PluginSummaryItem plugin) {
  final keys = {plugin.id, plugin.name}
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .toSet();
  return keys.contains('tiktok-mcp@bundled') ||
      keys.contains('tiktok-mcp') ||
      keys.contains('tiktok mcp');
}

String _defaultTikTokMcpRedirectUri(String runtimeBaseUrl) {
  return 'http://127.0.0.1:8765/api/oauth/tiktok/callback';
}

List<String> _parseTikTokScopes(String value) {
  final scopes = value
      .split(RegExp(r'[\s,]+'))
      .map((scope) => scope.trim())
      .where((scope) => scope.isNotEmpty)
      .toList();
  final seen = <String>{};
  return [
    for (final scope in scopes)
      if (seen.add(scope)) scope,
  ];
}

PluginMcpServerStatus? _tiktokMcpServer(PluginSummaryItem plugin) {
  for (final server in plugin.mcp.servers) {
    final name = server.declaredName.trim().toLowerCase();
    if (name == 'tiktok') {
      return server;
    }
  }
  return plugin.mcp.servers.isEmpty ? null : plugin.mcp.servers.first;
}

PluginSummaryItem? _pluginById(List<PluginSummaryItem> plugins, String id) {
  for (final plugin in plugins) {
    if (plugin.id == id) {
      return plugin;
    }
  }
  return null;
}

Map<String, dynamic> _mapValue(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return Map<String, dynamic>.from(value);
  }
  return const {};
}

String _tiktokMcpErrorMessage(Map<String, dynamic> payload, String fallback) {
  final error = _mapValue(payload['error']);
  final message = (error['message'] ?? '').toString().trim();
  if (message.isNotEmpty) {
    return message;
  }
  return fallback.trim().isEmpty ? 'TikTok MCP request failed.' : fallback;
}

_TikTokMcpCallbackInput? _parseTikTokCallback(String value, String state) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return null;
  }
  var code = trimmed;
  var parsedState = state.trim();
  final uri = Uri.tryParse(trimmed);
  if (uri != null && uri.queryParameters.isNotEmpty) {
    code = uri.queryParameters['code']?.trim() ?? '';
    parsedState = uri.queryParameters['state']?.trim() ?? parsedState;
  }
  if (code.isEmpty) {
    return null;
  }
  return _TikTokMcpCallbackInput(code: code, state: parsedState);
}

class _PluginDetailMeta extends StatelessWidget {
  const _PluginDetailMeta({required this.plugin});

  final PluginSummaryItem plugin;

  @override
  Widget build(BuildContext context) {
    final actions = _pluginActionItems(plugin);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _PluginDetailSection(
          title: 'Information',
          children: [
            _PluginInfoRow(label: 'Plugin ID', value: plugin.id),
            _PluginInfoRow(label: 'Author', value: _pluginAuthor(plugin)),
            _PluginInfoRow(label: 'Origin', value: _pluginOrigin(plugin)),
            _PluginInfoRow(label: 'Kind', value: _pluginKindLabel(plugin)),
            _PluginInfoRow(
              label: 'Right Panel',
              value: plugin.hasRightSidebarTabs ? 'Supported' : 'Not declared',
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Privacy',
          children: [
            Text(
              _pluginPrivacyText(plugin),
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Actions',
          children: actions.isEmpty
              ? [
                  Text(
                    'No plugin actions are declared for this UI.',
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ]
              : [
                  for (final item in actions)
                    _PluginDetailBullet(title: item.title, body: item.body),
                ],
        ),
      ],
    );
  }
}

class _PluginDetailSection extends StatelessWidget {
  const _PluginDetailSection({
    required this.title,
    required this.children,
  });

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              height: 1.2,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 10),
          ...children,
        ],
      ),
    );
  }
}

class _PluginIncludeRow extends StatelessWidget {
  const _PluginIncludeRow({required this.item});

  final _PluginIncludeItem item;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: context.tcPalette.panelSoft,
              shape: BoxShape.circle,
              border: Border.all(color: context.tcPalette.line),
            ),
            child: Icon(item.icon, color: context.tcPalette.muted, size: 17),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(text: item.title),
                      TextSpan(
                        text: '  ${item.kind}',
                        style: TextStyle(color: context.tcPalette.muted),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (item.body.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    item.body,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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

class _PluginDetailBullet extends StatelessWidget {
  const _PluginDetailBullet({
    required this.title,
    required this.body,
  });

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 5),
            child: Icon(Icons.circle, size: 5, color: context.tcPalette.muted),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (body.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    body,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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

class _PluginDetailStep extends StatelessWidget {
  const _PluginDetailStep({required this.number, required this.text});

  final int number;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 18,
            height: 18,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: context.tcPalette.panelSoft,
              borderRadius: BorderRadius.circular(9),
              border: Border.all(color: context.tcPalette.line),
            ),
            child: Text(
              '$number',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 10,
                height: 1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginInfoRow extends StatelessWidget {
  const _PluginInfoRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final displayValue = value.trim().isEmpty ? 'Unknown' : value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 86,
            child: Text(
              label,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Text(
              displayValue,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 12,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginDetailPill extends StatelessWidget {
  const _PluginDetailPill({
    required this.label,
    required this.color,
  });

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.24)),
      ),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 180),
        child: Text(
          label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: color,
            fontSize: 10,
            height: 1.1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _McpProviderHeroBanner extends StatelessWidget {
  const _McpProviderHeroBanner({
    required this.compact,
    required this.customBusy,
    required this.marketplaceBusy,
    required this.onAddCustom,
    required this.onOpenMarketplace,
  });

  final bool compact;
  final bool customBusy;
  final bool marketplaceBusy;
  final VoidCallback? onAddCustom;
  final VoidCallback? onOpenMarketplace;

  @override
  Widget build(BuildContext context) {
    final actions = Wrap(
      alignment: WrapAlignment.center,
      spacing: 10,
      runSpacing: 10,
      children: [
        _McpProviderHeroButton(
          icon: Icons.storefront_outlined,
          label: marketplaceBusy ? 'Loading' : 'Marketplace',
          busy: marketplaceBusy,
          onTap: onOpenMarketplace,
        ),
        _McpProviderHeroButton(
          icon: Icons.add_link,
          label: customBusy ? 'Adding' : 'Custom remote',
          busy: customBusy,
          onTap: onAddCustom,
        ),
      ],
    );
    return ClipRRect(
      borderRadius: BorderRadius.circular(20),
      child: SizedBox(
        height: compact ? 168 : 182,
        child: Stack(
          fit: StackFit.expand,
          children: [
            const CustomPaint(painter: _PluginAbstractBannerPainter()),
            Container(color: const Color(0x33101016)),
            Align(
              alignment: Alignment.center,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      constraints: const BoxConstraints(maxWidth: 560),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 12,
                        vertical: 8,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0xee17171d),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: const Color(0x555c5c68)),
                        boxShadow: const [
                          BoxShadow(
                            color: Color(0x66000000),
                            blurRadius: 18,
                            offset: Offset(0, 10),
                          ),
                        ],
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(
                            Icons.hub_outlined,
                            color: Color(0xffffa9a1),
                            size: 20,
                          ),
                          const SizedBox(width: 7),
                          Flexible(
                            child: Text.rich(
                              const TextSpan(
                                children: [
                                  TextSpan(
                                    text: 'MCP Providers ',
                                    style: TextStyle(
                                      color: Color(0xffffa9a1),
                                      fontWeight: tcAppStrongFontWeight,
                                    ),
                                  ),
                                  TextSpan(
                                    text:
                                        'install remote tools, docs, search, data, and workflow servers',
                                  ),
                                ],
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: Colors.white.withValues(alpha: 0.92),
                                fontSize: 13,
                                height: 1.1,
                                fontWeight: tcAppFontWeight,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 22),
                    actions,
                  ],
                ),
              ),
            ),
            Positioned(
              right: 24,
              top: 0,
              bottom: 0,
              child: Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: List.generate(5, (index) {
                    return Container(
                      width: 7,
                      height: 7,
                      margin: const EdgeInsets.symmetric(vertical: 4),
                      decoration: BoxDecoration(
                        color: index == 0
                            ? const Color(0xff050505)
                            : const Color(0x55111118),
                        shape: BoxShape.circle,
                      ),
                    );
                  }),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _McpProviderHeroButton extends StatelessWidget {
  const _McpProviderHeroButton({
    required this.icon,
    required this.label,
    required this.busy,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final bool busy;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(9),
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: busy ? null : onTap,
        child: SizedBox(
          height: 34,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (busy)
                  const SizedBox(
                    width: 14,
                    height: 14,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                else
                  Icon(icon, color: context.tcPalette.softGrey, size: 16),
                const SizedBox(width: 6),
                Text(
                  label,
                  style: const TextStyle(
                    color: Color(0xff242424),
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginHeroBanner extends StatelessWidget {
  const _PluginHeroBanner({
    required this.plugin,
    required this.compact,
    required this.onTryInChat,
  });

  final PluginSummaryItem? plugin;
  final bool compact;
  final VoidCallback onTryInChat;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    return ClipRRect(
      borderRadius: BorderRadius.circular(20),
      child: SizedBox(
        height: compact ? 150 : 170,
        child: Stack(
          fit: StackFit.expand,
          children: [
            const CustomPaint(painter: _PluginAbstractBannerPainter()),
            Container(color: const Color(0x33101016)),
            Align(
              alignment: Alignment.center,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _PluginHeroPrompt(plugin: currentPlugin),
                    const SizedBox(height: 24),
                    _PluginTryButton(onTap: onTryInChat),
                  ],
                ),
              ),
            ),
            Positioned(
              right: 24,
              top: 0,
              bottom: 0,
              child: Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: List.generate(5, (index) {
                    return Container(
                      width: 7,
                      height: 7,
                      margin: const EdgeInsets.symmetric(vertical: 4),
                      decoration: BoxDecoration(
                        color: index == 0
                            ? const Color(0xff050505)
                            : const Color(0x55111118),
                        shape: BoxShape.circle,
                      ),
                    );
                  }),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginHeroPrompt extends StatelessWidget {
  const _PluginHeroPrompt({required this.plugin});

  final PluginSummaryItem? plugin;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    final title = currentPlugin?.name.trim().isNotEmpty == true
        ? currentPlugin!.name.trim()
        : 'Plugins';
    final action = _pluginHeroAction(currentPlugin);
    return Container(
      constraints: const BoxConstraints(maxWidth: 540),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0xee17171d),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0x555c5c68)),
        boxShadow: const [
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 18,
            offset: Offset(0, 10),
          ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _PluginLogoMark(plugin: currentPlugin, size: 20, compact: true),
          const SizedBox(width: 7),
          Flexible(
            child: Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: '$title ',
                    style: const TextStyle(
                      color: Color(0xffffa9a1),
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                  TextSpan(text: action),
                ],
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 13,
                height: 1.1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginTryButton extends StatelessWidget {
  const _PluginTryButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(9),
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: onTap,
        child: const SizedBox(
          height: 34,
          child: Padding(
            padding: EdgeInsets.symmetric(horizontal: 14),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.forum_outlined, color: Color(0xff242424), size: 16),
                SizedBox(width: 6),
                Text(
                  'Try in chat',
                  style: TextStyle(
                    color: Color(0xff242424),
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginSectionHeader extends StatelessWidget {
  const _PluginSectionHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 14,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(height: 9),
        const Divider(color: Color(0xff272727), height: 1),
      ],
    );
  }
}

class _PluginFeaturedGrid extends StatelessWidget {
  const _PluginFeaturedGrid({
    required this.plugins,
    required this.busyId,
    required this.compact,
    required this.onOpen,
    required this.onToggle,
  });

  final List<PluginSummaryItem> plugins;
  final String? busyId;
  final bool compact;
  final ValueChanged<PluginSummaryItem> onOpen;
  final ValueChanged<PluginSummaryItem> onToggle;

  @override
  Widget build(BuildContext context) {
    if (compact) {
      return Column(
        children: [
          for (final plugin in plugins)
            _PluginFeaturedRow(
              plugin: plugin,
              busy: busyId == plugin.id,
              onOpen: () => onOpen(plugin),
              onToggle: () => onToggle(plugin),
            ),
        ],
      );
    }
    final left = <PluginSummaryItem>[];
    final right = <PluginSummaryItem>[];
    for (var i = 0; i < plugins.length; i += 1) {
      (i.isEven ? left : right).add(plugins[i]);
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Column(
            children: [
              for (final plugin in left)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
        const SizedBox(width: 24),
        Expanded(
          child: Column(
            children: [
              for (final plugin in right)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _PluginFeaturedRow extends StatelessWidget {
  const _PluginFeaturedRow({
    required this.plugin,
    required this.busy,
    required this.onOpen,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onOpen;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final subtitle = plugin.lastError.trim().isNotEmpty
        ? plugin.lastError.trim()
        : _pluginSubtitle(plugin);
    final subtitleColor =
        plugin.lastError.trim().isNotEmpty ? tcRed : const Color(0xffababab);
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
            child: Row(
              children: [
                _PluginLogoMark(plugin: plugin, size: 38),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        plugin.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                          height: 1.1,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: subtitleColor,
                          fontSize: 12,
                          fontWeight: tcAppFontWeight,
                          height: 1.16,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                _PluginInstallControl(
                  enabled: plugin.enabled,
                  busy: busy,
                  onTap: onToggle,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginInstallControl extends StatelessWidget {
  const _PluginInstallControl({
    required this.enabled,
    required this.busy,
    required this.onTap,
  });

  final bool enabled;
  final bool busy;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    if (busy) {
      return const SizedBox(
        width: 32,
        height: 32,
        child: Center(
          child: SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    if (enabled) {
      return Tooltip(
        message: 'Disable plugin',
        child: InkResponse(
          radius: 22,
          onTap: onTap,
          child: const SizedBox(
            width: 32,
            height: 32,
            child: Icon(Icons.check, color: Color(0xff777777), size: 18),
          ),
        ),
      );
    }
    return Tooltip(
      message: 'Enable plugin',
      child: InkResponse(
        radius: 22,
        onTap: onTap,
        child: Container(
          width: 32,
          height: 32,
          decoration: const BoxDecoration(
            color: Color(0xff242424),
            shape: BoxShape.circle,
          ),
          child: Icon(Icons.add, color: context.tcPalette.text, size: 20),
        ),
      ),
    );
  }
}

class _PluginLogoMark extends StatelessWidget {
  const _PluginLogoMark({
    required this.plugin,
    required this.size,
    this.compact = false,
  });

  final PluginSummaryItem? plugin;
  final double size;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final style = _pluginLogoStyle(plugin);
    final radius = compact ? 5.0 : 9.0;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: style.background,
        borderRadius: BorderRadius.circular(radius),
        border: Border.all(color: style.border),
      ),
      child: Center(
        child: Icon(style.icon, color: style.foreground, size: size * 0.56),
      ),
    );
  }
}

class _PluginErrorBanner extends StatelessWidget {
  const _PluginErrorBanner({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    final errorText = message.trim();
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0x22ff6b8a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x55ff6b8a)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Text(
              errorText,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: tcRed, fontSize: 12),
            ),
          ),
          if (errorText.isNotEmpty) ...[
            const SizedBox(width: 10),
            Tooltip(
              message: 'Copy error',
              child: InkWell(
                borderRadius: BorderRadius.circular(6),
                onTap: () async {
                  await Clipboard.setData(ClipboardData(text: errorText));
                  if (context.mounted) {
                    showTasteCodeToast(context, 'Copied error to clipboard');
                  }
                },
                child: const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 6, vertical: 4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.copy, color: tcRed, size: 14),
                      SizedBox(width: 4),
                      Text(
                        'Copy',
                        style: TextStyle(
                          color: tcRed,
                          fontSize: 11,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _PluginEmptyState extends StatelessWidget {
  const _PluginEmptyState({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 30),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.extension_outlined, color: Color(0xff777777)),
            const SizedBox(height: 10),
            Text(
              label,
              style: const TextStyle(
                color: Color(0xff9a9a9a),
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginAbstractBannerPainter extends CustomPainter {
  const _PluginAbstractBannerPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final base = Paint()
      ..shader = ui.Gradient.linear(
        rect.topLeft,
        rect.bottomRight,
        const [
          Color(0xff11306d),
          Color(0xff22218c),
          Color(0xff72507e),
        ],
        const [0, 0.56, 1],
      );
    canvas.drawRect(rect, base);

    final leftBand = Path()
      ..moveTo(-size.width * 0.12, size.height * 0.08)
      ..cubicTo(
        size.width * 0.22,
        size.height * 0.12,
        size.width * 0.28,
        size.height * 0.7,
        size.width * 0.57,
        size.height * 0.84,
      )
      ..lineTo(size.width * 0.38, size.height * 1.15)
      ..cubicTo(
        size.width * 0.06,
        size.height * 0.88,
        -size.width * 0.08,
        size.height * 0.58,
        -size.width * 0.12,
        size.height * 0.08,
      )
      ..close();
    canvas.drawPath(
      leftBand,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(0, size.height * 0.1),
          Offset(size.width * 0.55, size.height),
          const [
            Color(0x8cd5dfd4),
            Color(0x2d89a8ff),
            Color(0x00000000),
          ],
          const [0, 0.56, 1],
        ),
    );

    final topRibbon = Path()
      ..moveTo(size.width * 0.35, -size.height * 0.08)
      ..cubicTo(
        size.width * 0.55,
        size.height * 0.22,
        size.width * 0.72,
        size.height * 0.3,
        size.width * 1.08,
        size.height * 0.12,
      )
      ..lineTo(size.width * 1.08, size.height * 0.52)
      ..cubicTo(
        size.width * 0.75,
        size.height * 0.64,
        size.width * 0.6,
        size.height * 0.42,
        size.width * 0.44,
        size.height * 0.22,
      )
      ..close();
    canvas.drawPath(
      topRibbon,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.38, 0),
          Offset(size.width, size.height * 0.46),
          const [
            Color(0x666668b8),
            Color(0x4a4a2c84),
            Color(0x00000000),
          ],
          const [0, 0.62, 1],
        ),
    );

    final rightVeil = Path()
      ..moveTo(size.width * 0.82, -size.height * 0.1)
      ..cubicTo(
        size.width * 0.78,
        size.height * 0.28,
        size.width * 0.86,
        size.height * 0.66,
        size.width * 0.96,
        size.height * 1.1,
      )
      ..lineTo(size.width * 1.12, size.height * 1.1)
      ..lineTo(size.width * 1.12, -size.height * 0.1)
      ..close();
    canvas.drawPath(
      rightVeil,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.78, 0),
          Offset(size.width, size.height),
          const [
            Color(0x3ffff1df),
            Color(0x23d3c6ff),
            Color(0x00000000),
          ],
          const [0, 0.5, 1],
        ),
    );

    canvas.drawRect(rect, Paint()..color = const Color(0x20020b20));
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

class _PluginLogoStyle {
  const _PluginLogoStyle({
    required this.icon,
    required this.background,
    required this.foreground,
    required this.border,
  });

  final IconData icon;
  final Color background;
  final Color foreground;
  final Color border;
}

class _PluginDetailItem {
  const _PluginDetailItem({required this.title, required this.body});

  final String title;
  final String body;
}

class _PluginIncludeItem {
  const _PluginIncludeItem({
    required this.title,
    required this.kind,
    required this.body,
    required this.icon,
  });

  final String title;
  final String kind;
  final String body;
  final IconData icon;
}

bool _pluginListsDiffer(
  List<PluginSummaryItem> left,
  List<PluginSummaryItem> right,
) {
  if (left.length != right.length) {
    return true;
  }
  for (var i = 0; i < left.length; i += 1) {
    if (left[i].id != right[i].id ||
        left[i].enabled != right[i].enabled ||
        left[i].state != right[i].state ||
        left[i].lastError != right[i].lastError) {
      return true;
    }
  }
  return false;
}

List<_PluginIncludeItem> _pluginIncludeItems(PluginSummaryItem plugin) {
  final items = <_PluginIncludeItem>[];
  for (final tool in plugin.mcp.tools) {
    final title = tool.name.trim();
    if (title.isEmpty) {
      continue;
    }
    items.add(_PluginIncludeItem(
      title: title,
      kind: 'MCP Tool',
      body: _pluginMcpToolBody(plugin, tool),
      icon: Icons.hub_outlined,
    ));
  }
  if (items.isEmpty && plugin.mcp.toolCount > 0) {
    items.add(_PluginIncludeItem(
      title:
          '${plugin.mcp.toolCount} MCP tool${plugin.mcp.toolCount == 1 ? '' : 's'}',
      kind: 'MCP',
      body: 'Provided by this plugin\'s MCP server.',
      icon: Icons.hub_outlined,
    ));
  }
  final client = plugin.mcpClient;
  if (items.isEmpty &&
      client.isMcpConnectClient &&
      client.discoveredToolCount > 0) {
    items.add(_PluginIncludeItem(
      title:
          '${client.discoveredToolCount} MCP tool${client.discoveredToolCount == 1 ? '' : 's'}',
      kind: 'MCP',
      body: client.serverKey.trim().isEmpty
          ? 'Discovered through this MCP client.'
          : 'Discovered through ${client.serverKey.trim()}.',
      icon: Icons.hub_outlined,
    ));
  }
  return items.take(20).toList();
}

String _pluginMcpToolBody(PluginSummaryItem plugin, PluginMcpToolItem tool) {
  final description = tool.description.trim();
  if (description.isNotEmpty &&
      _pluginToolLabelKey(description) != _pluginToolLabelKey(tool.name)) {
    return description;
  }
  final server = tool.serverName.trim();
  if (server.isNotEmpty) {
    return 'Provided by the $server MCP server.';
  }
  if (plugin.mcp.declaredCount > 1) {
    return 'Provided by one of this plugin\'s MCP servers.';
  }
  return 'Provided by this plugin\'s MCP server.';
}

String _pluginToolLabelKey(String value) {
  return value.toLowerCase().replaceAll(RegExp(r'[^a-z0-9]+'), '');
}

List<_PluginDetailItem> _pluginFeatureItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    final body = tab.description.trim().isNotEmpty
        ? tab.description.trim()
        : tab.actions.isEmpty
            ? 'Adds a ${tab.title.trim()} workflow surface.'
            : 'Includes ${tab.actions.length} workflow action${tab.actions.length == 1 ? '' : 's'}.';
    items.add(_PluginDetailItem(title: tab.title.trim(), body: body));
  }
  if (items.isEmpty && plugin.description.trim().isNotEmpty) {
    items.add(_PluginDetailItem(
      title: plugin.name.trim(),
      body: plugin.description.trim(),
    ));
  }
  if (items.isEmpty) {
    items.add(_PluginDetailItem(
      title: 'Workspace extension',
      body: plugin.toolCount > 0
          ? 'Provides ${plugin.toolCount} runtime tool${plugin.toolCount == 1 ? '' : 's'} for this workspace.'
          : 'Extends TasteCode with plugin-defined behavior.',
    ));
  }
  return items;
}

List<String> _pluginGuideItems(PluginSummaryItem plugin) {
  final guide = <String>[
    plugin.enabled
        ? 'The plugin is enabled for this workspace.'
        : 'Enable the plugin with the plus button before using its tools.',
  ];
  if (plugin.hasRightSidebarTabs) {
    guide.add(
      'Open the plugin tab from the right panel when you want guided actions.',
    );
  }
  final firstAction = _firstPluginAction(plugin);
  if (firstAction != null) {
    guide.add(
      'Start with "${firstAction.label}" for the most direct workflow.',
    );
  } else if (plugin.toolCount > 0) {
    guide.add('Ask TasteCode to use ${plugin.name} in chat.');
  }
  guide.add(
    'Review plugin output before applying changes to files, services, or connected accounts.',
  );
  return guide;
}

List<_PluginDetailItem> _pluginUseCaseItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    for (final action in tab.actions) {
      items.add(_PluginDetailItem(
        title: action.label.trim(),
        body: action.description.trim().isNotEmpty
            ? action.description.trim()
            : 'Run this from the ${tab.title.trim()} workflow.',
      ));
    }
  }
  if (items.isEmpty && plugin.description.trim().isNotEmpty) {
    items.add(_PluginDetailItem(
      title: 'Use in chat',
      body: plugin.description.trim(),
    ));
  }
  if (items.isEmpty) {
    items.add(const _PluginDetailItem(
      title: 'Extend a workspace',
      body: 'Use this plugin when the current project needs its runtime tools.',
    ));
  }
  return items.take(6).toList();
}

List<_PluginDetailItem> _pluginActionItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    for (final action in tab.actions) {
      final tool = action.tool.trim().isNotEmpty
          ? action.tool.trim()
          : tab.tool.trim().isNotEmpty
              ? tab.tool.trim()
              : plugin.name.trim();
      items.add(_PluginDetailItem(
        title: action.label.trim(),
        body: [
          if (action.description.trim().isNotEmpty) action.description.trim(),
          if (tool.isNotEmpty) 'Tool: $tool',
        ].join(' '),
      ));
    }
  }
  return items.take(8).toList();
}

PluginRightSidebarActionItem? _firstPluginAction(PluginSummaryItem plugin) {
  for (final tab in plugin.ui.rightSidebarTabs) {
    if (tab.actions.isNotEmpty) {
      return tab.actions.first;
    }
  }
  return null;
}

String _pluginAuthor(PluginSummaryItem plugin) {
  final id = plugin.id.trim();
  final root = plugin.root.trim();
  if (id.endsWith('@bundled') || root.contains('/go/plugins/')) {
    return 'TasteCode bundled';
  }
  if (id.contains('@')) {
    final suffix = id.split('@').last.trim();
    if (suffix.isNotEmpty) {
      return suffix;
    }
  }
  if (root.isNotEmpty) {
    return 'Local plugin';
  }
  return 'Runtime registry';
}

String _pluginOrigin(PluginSummaryItem plugin) {
  final root = plugin.root.trim();
  if (root.isEmpty) {
    return 'Runtime plugin registry';
  }
  if (root.contains('/go/plugins/')) {
    return 'Bundled with TasteCode';
  }
  return root;
}

String _pluginKindLabel(PluginSummaryItem plugin) {
  final kind = plugin.kind.trim();
  if (kind.isNotEmpty) {
    return kind;
  }
  return plugin.root.trim().isNotEmpty ? 'Local' : 'Plugin';
}

String _pluginPrivacyText(PluginSummaryItem plugin) {
  final origin = _pluginOrigin(plugin);
  return 'This UI reads manifest metadata from $origin. Enabling the plugin updates workspace settings. Plugin tools run through the TasteCode runtime and may access files or connected services according to the plugin implementation.';
}

String _builderLabel(_PluginBuilderFilter filter) {
  switch (filter) {
    case _PluginBuilderFilter.tasteCode:
      return 'Built by TasteCode';
    case _PluginBuilderFilter.all:
      return 'All builders';
  }
}

String _availabilityLabel(_PluginAvailabilityFilter filter) {
  switch (filter) {
    case _PluginAvailabilityFilter.all:
      return 'All';
    case _PluginAvailabilityFilter.enabled:
      return 'Enabled';
    case _PluginAvailabilityFilter.available:
      return 'Available';
  }
}

String _pluginHeroAction(PluginSummaryItem? plugin) {
  if (plugin == null) {
    return 'Find the workspace tools you need';
  }
  for (final tab in plugin.ui.rightSidebarTabs) {
    if (tab.actions.isNotEmpty) {
      final label = tab.actions.first.label.trim();
      if (label.isNotEmpty) {
        return label;
      }
    }
    if (tab.title.trim().isNotEmpty) {
      return tab.title.trim();
    }
  }
  if (plugin.description.trim().isNotEmpty) {
    return plugin.description.trim();
  }
  if (plugin.toolCount == 1) {
    return 'Add 1 workspace tool';
  }
  if (plugin.toolCount > 1) {
    return 'Add ${plugin.toolCount} workspace tools';
  }
  return 'Extend the current workspace';
}

String _pluginSubtitle(PluginSummaryItem plugin) {
  final description = plugin.description.trim();
  if (description.isNotEmpty) {
    return description;
  }
  if (plugin.toolCount == 1) {
    return '1 workspace tool';
  }
  if (plugin.toolCount > 1) {
    return '${plugin.toolCount} workspace tools';
  }
  final kind = plugin.kind.trim();
  if (kind.isNotEmpty) {
    return kind;
  }
  return 'Workspace plugin';
}

_PluginLogoStyle _pluginLogoStyle(PluginSummaryItem? plugin) {
  final label = '${plugin?.id ?? ''} ${plugin?.name ?? ''}'.toLowerCase();
  if (label.contains('github')) {
    return const _PluginLogoStyle(
      icon: Icons.code,
      background: Colors.white,
      foreground: Colors.black,
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('slack')) {
    return const _PluginLogoStyle(
      icon: Icons.tag,
      background: Colors.white,
      foreground: Color(0xff20c997),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('notion')) {
    return const _PluginLogoStyle(
      icon: Icons.article_outlined,
      background: Colors.white,
      foreground: Colors.black,
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('linear')) {
    return const _PluginLogoStyle(
      icon: Icons.stacked_line_chart,
      background: Color(0xff23242a),
      foreground: Colors.white,
      border: Color(0xff3d3f47),
    );
  }
  if (label.contains('gmail') || label.contains('email')) {
    return const _PluginLogoStyle(
      icon: Icons.mail_outline,
      background: Colors.white,
      foreground: Color(0xffea4335),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('calendar')) {
    return const _PluginLogoStyle(
      icon: Icons.calendar_month_outlined,
      background: Colors.white,
      foreground: Color(0xff4285f4),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('drive') || label.contains('sharepoint')) {
    return const _PluginLogoStyle(
      icon: Icons.cloud_outlined,
      background: Colors.white,
      foreground: Color(0xff1a73e8),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('team')) {
    return const _PluginLogoStyle(
      icon: Icons.groups_outlined,
      background: Colors.white,
      foreground: Color(0xff6264a7),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('superpower')) {
    return const _PluginLogoStyle(
      icon: Icons.bolt,
      background: Color(0xff202124),
      foreground: Color(0xff111111),
      border: Color(0xff34363a),
    );
  }
  if (label.contains('voice')) {
    return const _PluginLogoStyle(
      icon: Icons.mic_none,
      background: Color(0xff1e2a27),
      foreground: Color(0xff78e4c4),
      border: Color(0xff31463f),
    );
  }
  if (label.contains('video')) {
    return const _PluginLogoStyle(
      icon: Icons.videocam_outlined,
      background: Color(0xff1f2533),
      foreground: Color(0xff111111),
      border: Color(0xff313b52),
    );
  }
  if (label.contains('gsd')) {
    return const _PluginLogoStyle(
      icon: Icons.route_outlined,
      background: Color(0xff28251a),
      foreground: Color(0xff111111),
      border: Color(0xff4d4320),
    );
  }
  return const _PluginLogoStyle(
    icon: Icons.extension_outlined,
    background: Color(0xfff5f5f5),
    foreground: Color(0xff303030),
    border: Color(0x22ffffff),
  );
}
