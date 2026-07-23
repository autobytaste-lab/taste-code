// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
    required this.onStartSetup,
  });

  final PluginSummaryItem plugin;
  final String? busyId;
  final ValueChanged<PluginMcpServerStatus> onConnectOAuth;
  final ValueChanged<PluginMcpServerStatus> onOpenMcpProvider;
  final VoidCallback onStartSetup;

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
        if (plugin.ui.setup.isNotEmpty) ...[
          _PluginSetupCard(
            plugin: plugin,
            onStartSetup: onStartSetup,
          ),
          const SizedBox(height: 14),
        ],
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

class _PluginSetupCard extends StatelessWidget {
  const _PluginSetupCard({
    required this.plugin,
    required this.onStartSetup,
  });

  final PluginSummaryItem plugin;
  final VoidCallback onStartSetup;

  @override
  Widget build(BuildContext context) {
    final setup = plugin.ui.setup;
    final title = setup.title.trim().isEmpty
        ? 'Connect ${pluginDisplayName(plugin)}'
        : setup.title.trim();
    final description = setup.description.trim().isEmpty
        ? 'Authorize TasteCode to use this plugin with your account data.'
        : setup.description.trim();
    final actionLabel = setup.primaryActionLabel.trim().isEmpty
        ? 'Start setup'
        : setup.primaryActionLabel.trim();
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedPanel,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.lineSubtle),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.admin_panel_settings_outlined,
                  size: 18, color: context.tcPalette.blue),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    height: 1.2,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            description,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 12,
              height: 1.35,
            ),
          ),
          if (setup.scopes.isNotEmpty) ...[
            const SizedBox(height: 10),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final scope in setup.scopes.take(8))
                  _PluginDetailPill(
                    label: scope,
                    color: context.tcPalette.muted,
                  ),
              ],
            ),
          ],
          if (setup.requirements.isNotEmpty) ...[
            const SizedBox(height: 10),
            for (final requirement in setup.requirements.take(3))
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(Icons.check_circle_outline,
                        size: 14, color: context.tcPalette.muted),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Text(
                        requirement,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 11.5,
                          height: 1.3,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
          ],
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerLeft,
            child: FilledButton.icon(
              onPressed: onStartSetup,
              icon: const Icon(Icons.login_rounded, size: 16),
              label: Text(actionLabel),
              style: FilledButton.styleFrom(
                minimumSize: const Size(0, 32),
                padding: const EdgeInsets.symmetric(horizontal: 12),
                textStyle: const TextStyle(fontSize: 12),
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              ),
            ),
          ),
        ],
      ),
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

const _tiktokMcpDefaultScopes = <String>[
  'user.info.basic',
  'user.info.profile',
  'user.info.stats',
  'video.list',
];

bool _isTikTokMcpPlugin(PluginSummaryItem plugin) {
  final keys = {plugin.id, plugin.name}
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .toSet();
  return keys.contains('tiktok-mcp@bundled') ||
      keys.contains('tiktok-mcp') ||
      keys.contains('tiktok mcp');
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
