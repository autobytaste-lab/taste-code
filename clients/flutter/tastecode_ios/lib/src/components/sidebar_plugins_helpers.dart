// Extracted from sidebar_plugins.dart to keep plugin marketplace UI maintainable.
part of '../../main.dart';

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
      foreground: _yellow,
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
      foreground: _blue,
      border: Color(0xff313b52),
    );
  }
  if (label.contains('gsd')) {
    return const _PluginLogoStyle(
      icon: Icons.route_outlined,
      background: Color(0xff28251a),
      foreground: _yellow,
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
