// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
  if (label.contains('AutoByTaste')) {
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
