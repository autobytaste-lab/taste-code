// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
